// Package frameipc delivers real frames over a private Unix socket.
// It never listens on a network port.
package frameipc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/vasilsemuk/wayland-upwork-adapter/internal/snapshot"
	"golang.org/x/sys/unix"
)

const maxRequest = 4096
const maxPixels = 64_000_000
const maxResponse = 128 << 20

type Frame struct {
	PNG                     []byte
	Started, Finished       time.Time
	Position, LogicalSize   []int32
	TimestampBasis, Monitor string
}
type Source interface {
	Capture(context.Context) (Frame, error)
}
type Request struct {
	Op       string `json:"op"`
	MaxAgeMS int64  `json:"max_age_ms"`
}
type Response struct {
	Error          string             `json:"error,omitempty"`
	Snapshot       *snapshot.Snapshot `json:"snapshot,omitempty"`
	Started        time.Time          `json:"capture_started,omitempty"`
	Finished       time.Time          `json:"capture_finished,omitempty"`
	TimestampBasis string             `json:"timestamp_basis,omitempty"`
	Monitor        string             `json:"monitor,omitempty"`
	Position       []int32            `json:"position,omitempty"`
	LogicalSize    []int32            `json:"logical_size,omitempty"`
}

type Server struct {
	// Logger receives metadata only. Set before calling Serve.
	Logger    *slog.Logger
	listener  *net.UnixListener
	dir       string
	source    Source
	maxAge    time.Duration
	checkPeer func(*net.UnixConn) error
	mu        sync.Mutex
	active    map[*net.UnixConn]struct{}
}

// Listen creates a private, uniquely named directory and socket under an
// owner-only XDG runtime directory. No existing path is removed or reused.
func Listen(runtimeDir string, source Source, maxAge time.Duration) (*Server, error) {
	if source == nil || maxAge <= 0 || maxAge > 2*time.Minute {
		return nil, fmt.Errorf("source and a maximum age in (0, 2m] are required")
	}
	if !filepath.IsAbs(runtimeDir) {
		return nil, fmt.Errorf("runtime directory must be absolute")
	}
	info, err := os.Lstat(runtimeDir)
	if err != nil {
		return nil, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || stat.Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("runtime directory must be a user-owned private directory")
	}
	dir, err := os.MkdirTemp(runtimeDir, "wayup-frame-")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "capture.sock")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		os.Remove(dir)
		return nil, err
	}
	if err = os.Chmod(path, 0600); err != nil {
		l.Close()
		os.Remove(dir)
		return nil, err
	}
	return &Server{listener: l, dir: dir, source: source, maxAge: maxAge, checkPeer: VerifyPeer, active: make(map[*net.UnixConn]struct{})}, nil
}
func (s *Server) Path() string { return filepath.Join(s.dir, "capture.sock") }

// VerifyPeer rejects local connections from a different effective user.
func VerifyPeer(c *net.UnixConn) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var cred *unix.Ucred
	var sockErr error
	if err = raw.Control(func(fd uintptr) { cred, sockErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) }); err != nil {
		return err
	}
	if sockErr != nil {
		return sockErr
	}
	if cred.Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("peer UID is not the service user")
	}
	return nil
}

// Serve handles requests serially: at most one portal capture is active.
func (s *Server) Serve(ctx context.Context) error {
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			s.listener.Close()
			s.mu.Lock()
			for c := range s.active {
				c.Close()
			}
			s.mu.Unlock()
		case <-done:
		}
	}()
	for {
		conn, err := s.listener.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		s.mu.Lock()
		s.active[conn] = struct{}{}
		s.mu.Unlock()
		s.handle(ctx, conn)
		s.mu.Lock()
		delete(s.active, conn)
		s.mu.Unlock()
		conn.Close()
	}
}
func (s *Server) Close() error {
	err := s.listener.Close()
	removeErr := os.Remove(s.dir)
	if err != nil && !errors.Is(err, net.ErrClosed) {
		return err
	}
	return removeErr
}
func (s *Server) handle(ctx context.Context, conn *net.UnixConn) {
	if err := s.checkPeer(conn); err != nil {
		return
	}
	conn.SetDeadline(time.Now().Add(2 * time.Minute))
	rd := bufio.NewReader(io.LimitReader(conn, maxRequest+1))
	line, err := rd.ReadBytes('\n')
	if err != nil || len(line) > maxRequest {
		s.reply(conn, Response{Error: "invalid or oversized request"})
		return
	}
	var req Request
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&req); err != nil {
		s.reply(conn, Response{Error: "invalid request"})
		return
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		s.reply(conn, Response{Error: "invalid trailing request data"})
		return
	}
	if req.Op != "capture" || req.MaxAgeMS <= 0 || req.MaxAgeMS > s.maxAge.Milliseconds() {
		s.reply(conn, Response{Error: "unsupported operation or maximum age"})
		return
	}
	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	// A disconnected client must not leave an interactive portal request running.
	go func() { _, _ = rd.ReadByte(); cancel() }()
	frame, err := s.source.Capture(requestCtx)
	if err != nil {
		s.reply(conn, Response{Error: fmt.Sprintf("capture unavailable: %v", err)})
		return
	}
	maxAge := time.Duration(req.MaxAgeMS) * time.Millisecond
	if err = validateTime(frame, maxAge, time.Now()); err != nil {
		s.reply(conn, Response{Error: err.Error()})
		return
	}
	snap, err := snapshot.FromPNG(requestCtx, frame.PNG)
	if err != nil {
		s.reply(conn, Response{Error: fmt.Sprintf("frame conversion failed: %v", err)})
		return
	}
	if err = validateTime(frame, maxAge, time.Now()); err != nil {
		s.reply(conn, Response{Error: err.Error()})
		return
	}
	basis, monitor := frame.TimestampBasis, frame.Monitor
	if basis == "" {
		basis = "source-provided operation bounds; PipeWire buffer timestamp unavailable"
	}
	if monitor == "" {
		monitor = "one portal-selected monitor; identity unavailable"
	}
	s.reply(conn, Response{Snapshot: snap, Started: frame.Started, Finished: frame.Finished, TimestampBasis: basis, Monitor: monitor, Position: frame.Position, LogicalSize: frame.LogicalSize})
}
func (s *Server) reply(c *net.UnixConn, v Response) {
	if s.Logger != nil {
		if v.Error != "" {
			s.Logger.Error("screenshot request refused", "error", v.Error)
		}
		if v.Snapshot != nil {
			s.Logger.Info("JPEG ready for local client", "width", v.Snapshot.Width, "height", v.Snapshot.Height, "bytes", len(v.Snapshot.Blob))
		}
	}
	if err := json.NewEncoder(c).Encode(v); err != nil && s.Logger != nil {
		s.Logger.Warn("local screenshot delivery failed", "error", err)
	}
}

func validateTime(f Frame, maxAge time.Duration, now time.Time) error {
	if f.Started.IsZero() || f.Finished.IsZero() || f.Started.After(f.Finished) || f.Finished.After(now) || now.Sub(f.Started) > maxAge {
		return fmt.Errorf("frame unavailable or too old")
	}
	return nil
}
