package frameipc

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vasilsemuk/wayland-upwork-adapter/internal/portal"
)

// Critical client failures formerly covered through the retired branch sandbox.
func TestClientRefusesMissingUnsafeClosedAndTimedOut(t *testing.T) {
	for _, mode := range []string{"missing", "unsafe", "closed", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			socket := filepath.Join(t.TempDir(), "missing.sock")
			if mode != "missing" {
				s := testServer(t, sourceFunc(func(ctx context.Context) (Frame, error) {
					if mode == "timeout" {
						<-ctx.Done()
						return Frame{}, ctx.Err()
					}
					return Frame{}, portal.ErrSessionClosed
				}), nil)
				socket = s.Path()
				if mode == "unsafe" {
					if err := os.Chmod(socket, 0600|0066); err != nil {
						t.Fatal(err)
					}
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			response, err := Capture(ctx, socket, time.Second)
			if err == nil || response.Snapshot != nil {
				t.Fatalf("accepted %s: %v", mode, err)
			}
		})
	}
}

func TestClientRefusesMalformedResponses(t *testing.T) {
	for _, payload := range []string{"{bad json}\n", `{"snapshot":{"blob":"/9j/2Q==","width":10,"height":8}}` + "\n", "{}\n"} {
		t.Run(strings.TrimSpace(payload), func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Chmod(dir, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "sock")
			listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			if err = os.Chmod(path, 0600); err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(time.Second))
				var request [4096]byte
				conn.Read(request[:])
				io.WriteString(conn, payload)
			}()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			response, err := Capture(ctx, path, time.Second)
			if err == nil || response.Snapshot != nil {
				t.Fatalf("accepted malformed result: %v", err)
			}
			<-done
		})
	}
}
