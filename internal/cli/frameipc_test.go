package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vasilsemuk/wayland-upwork-adapter/internal/frameipc"
	"github.com/vasilsemuk/wayland-upwork-adapter/internal/portal"
)

type testFrameSession struct {
	ctx    context.Context
	png    []byte
	closed chan struct{}
	once   sync.Once
}

func (s *testFrameSession) Done() <-chan struct{} { return s.ctx.Done() }
func (s *testFrameSession) Err() error            { return context.Cause(s.ctx) }
func (s *testFrameSession) Close()                { s.once.Do(func() { close(s.closed) }) }
func (s *testFrameSession) Capture(context.Context) ([]portal.Frame, error) {
	if err := s.Err(); err != nil {
		return nil, err
	}
	return []portal.Frame{{PNG: s.png}}, nil
}

func TestFrameServerReportsLeaseLossWithoutAnotherCapture(t *testing.T) {
	runtimeDir, err := os.MkdirTemp("", "wayup-health-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(runtimeDir)
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	img.Set(1, 1, color.White)
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	leaseCtx, revoke := context.WithCancelCause(context.Background())
	defer revoke(context.Canceled)
	session := &testFrameSession{ctx: leaseCtx, png: pngData.Bytes(), closed: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	lines := make(chan string, 2)
	go func() {
		scan := bufio.NewScanner(r)
		for scan.Scan() {
			lines <- scan.Text()
		}
	}()
	done := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		done <- serveFrameSession(ctx, session, time.Minute, w, slog.New(slog.NewTextHandler(io.Discard, nil)))
	}()
	defer func() {
		cancel()
		r.Close()
		w.Close()
		select {
		case <-finished:
		case <-time.After(time.Second):
			t.Error("capture service leaked after test")
		}
	}()
	readLine := func() string {
		t.Helper()
		select {
		case line := <-lines:
			return line
		case <-time.After(time.Second):
			t.Fatal("capture service did not publish its state")
			return ""
		}
	}
	socket := readLine()
	callCtx, cancelCall := context.WithTimeout(ctx, 2*time.Second)
	defer cancelCall()
	if _, err := frameipc.Capture(callCtx, socket, time.Second); err != nil {
		t.Fatal(err)
	}
	revoke(errors.New("permission revoked"))
	if got := readLine(); got != frameipc.CaptureUnavailable {
		t.Fatalf("invalid state event: %q", got)
	}
	select {
	case <-session.closed:
	case <-time.After(time.Second):
		t.Fatal("invalidated Portal lease was not closed")
	}
	if _, err := frameipc.Capture(callCtx, socket, time.Second); err == nil || !strings.Contains(err.Error(), "permission revoked") {
		t.Fatalf("lost session returned a screenshot or wrong error: %v", err)
	}
	select {
	case err := <-done:
		t.Fatalf("server exited instead of returning explicit capture errors: %v", err)
	default:
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("server failed to stop")
	}
}
