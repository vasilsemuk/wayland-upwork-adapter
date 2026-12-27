package labrun

import (
	"bytes"
	"context"
	"fmt"
	"github.com/vasilsemuk/wayland-upwork-adapter/internal/portal"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/vasilsemuk/wayland-upwork-adapter/internal/frameipc"
)

type fixtureSource struct {
	png   []byte
	calls atomic.Int32
}

func (s *fixtureSource) Capture(context.Context) (frameipc.Frame, error) {
	if s.calls.Add(1) > 1 && os.Getenv("WAYUP_FIXTURE_CAPTURE_LOSS") == "1" {
		return frameipc.Frame{}, portal.ErrSessionClosed
	}
	now := time.Now()
	return frameipc.Frame{PNG: s.png, Started: now, Finished: now}, nil
}
func TestLabRunChild(t *testing.T) {
	if os.Getenv("WAYUP_RUN_FIXTURE") != "1" {
		return
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	img.Set(1, 1, color.White)
	var b bytes.Buffer
	png.Encode(&b, img)
	server, e := frameipc.Listen(os.Getenv("WAYUP_FIXTURE_RUNTIME"), &fixtureSource{png: b.Bytes()}, time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	defer server.Close()
	fmt.Fprintln(os.Stdout, server.Path())
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	if trigger := os.Getenv("WAYUP_FIXTURE_LOSS_TRIGGER"); trigger != "" {
		go func() {
			ticker := time.NewTicker(10 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if _, err := os.Stat(trigger); err == nil {
						if os.Getenv("WAYUP_FIXTURE_EXIT_AFTER_LOSS") == "1" {
							cancel()
						} else {
							fmt.Fprintln(os.Stdout, "capture-unavailable")
						}
						return
					}
				}
			}
		}()
	}
	if e = server.Serve(ctx); e != nil {
		t.Fatal(e)
	}
}
