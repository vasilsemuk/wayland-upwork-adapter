package hyprland

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCaptureLayoutInvalidation(t *testing.T) {
	for _, event := range []string{"monitoraddedv2", "monitorremoved", "configreloaded", "EOF"} {
		t.Run(event, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("XDG_RUNTIME_DIR", dir)
			t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "test")
			p := filepath.Join(dir, "hypr", "test")
			if e := os.MkdirAll(p, 0700); e != nil {
				t.Fatal(e)
			}
			listener, e := net.Listen("unix", filepath.Join(p, ".socket2.sock"))
			if e != nil {
				t.Fatal(e)
			}
			defer listener.Close()
			go func() {
				c, e := listener.Accept()
				if e != nil {
					return
				}
				defer c.Close()
				c.Write([]byte("activewindowv2>>ignored\n"))
				if event != "EOF" {
					c.Write([]byte(event + ">>\n"))
				}
			}()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			e = WatchCaptureLayout(ctx)
			if e == nil || ctx.Err() != nil {
				t.Fatalf("missing invalidation: %v", e)
			}
			if event != "EOF" && !strings.Contains(e.Error(), event) {
				t.Fatal(e)
			}
		})
	}
}
