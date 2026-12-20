package labrun

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/vasilsemuk/wayland-upwork-adapter/internal/frameipc"
)

// A single launch request is accepted per adapter lifetime. The adapter owns
// the application process; the second CLI only requests its explicit launch.
type launchGate struct{ listener *net.UnixListener }

func openLaunchGate(captureSocket string) (*launchGate, error) {
	path := filepath.Join(filepath.Dir(captureSocket), "launch.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(path, 0600); err != nil {
		listener.Close()
		return nil, err
	}
	return &launchGate{listener: listener}, nil
}

func (g *launchGate) Close() { _ = g.listener.Close() }

func (g *launchGate) Wait(ctx context.Context) (*net.UnixConn, error) {
	defer g.Close()
	type result struct {
		conn *net.UnixConn
		err  error
	}
	requests := make(chan result)
	go func() {
		for {
			conn, err := g.listener.AcceptUnix()
			if err != nil {
				select {
				case requests <- result{err: err}:
				case <-ctx.Done():
				}
				return
			}
			if frameipc.VerifyPeer(conn) != nil {
				conn.Close()
				continue
			}
			conn.SetDeadline(time.Now().Add(5 * time.Second))
			stop := context.AfterFunc(ctx, func() { conn.Close() })
			line, err := bufio.NewReader(io.LimitReader(conn, 32)).ReadString('\n')
			stop()
			if err != nil || line != "launch\n" {
				conn.Close()
				continue
			}
			// The caller sends the reply only after validating capture and starting
			// the child. No second accepted connection can launch another process.
			conn.SetDeadline(time.Now().Add(15 * time.Second))
			select {
			case requests <- result{conn: conn}:
				return
			case <-ctx.Done():
				conn.Close()
				return
			}
		}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case request := <-requests:
		return request.conn, request.err
	}
}

// LaunchUpwork asks an already authorized adapter to start its prepared copy.
// It never starts the system application or bypasses capture readiness checks.
func LaunchUpwork(ctx context.Context, copyDir string) error {
	copyDir, err := filepath.Abs(copyDir)
	if err != nil {
		return err
	}
	state, err := readDesktopSession(copyDir, false)
	if err != nil {
		return err
	}
	path := filepath.Join(filepath.Dir(state.Socket), "launch.sock")
	info, err := os.Lstat(path)
	if err != nil {
		return errors.New("adapter is not waiting for launch; start wayup adapter start (or make adapter), or check whether its Upwork copy is already running")
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || info.Mode()&os.ModeSocket == 0 || info.Mode().Perm()&0077 != 0 || owner.Uid != uint32(os.Geteuid()) {
		return errors.New("unsafe adapter launch socket")
	}
	raw, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return fmt.Errorf("connect to adapter: %w", err)
	}
	conn, ok := raw.(*net.UnixConn)
	if !ok {
		raw.Close()
		return errors.New("adapter launch connection is not a Unix socket")
	}
	defer conn.Close()
	if err = frameipc.VerifyPeer(conn); err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(15 * time.Second))
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if _, err = io.WriteString(conn, "launch\n"); err != nil {
		return err
	}
	reply, err := bufio.NewReader(io.LimitReader(conn, 512)).ReadString('\n')
	if err != nil {
		return fmt.Errorf("launch result unavailable; check the adapter terminal before retrying: %w", err)
	}
	if reply != "OK\n" {
		return errors.New("adapter refused launch; see the error in its terminal")
	}
	return nil
}
