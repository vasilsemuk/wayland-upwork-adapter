package portal

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

type fakeScreenCast struct {
	conn        *dbus.Conn
	seq         int
	success     bool
	multiple    bool
	cursor      uint32
	closeOnOpen bool
	fd          dbus.UnixFD
}

func (p *fakeScreenCast) response(code uint32, values map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	p.seq++
	path := dbus.ObjectPath(fmt.Sprintf("/org/freedesktop/portal/desktop/request/test/r%d", p.seq))
	if err := p.conn.Emit(path, "org.freedesktop.portal.Request.Response", code, values); err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return path, nil
}
func (p *fakeScreenCast) CreateSession(opts map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	v, ok := opts["session_handle_token"]
	if !ok || v.Signature().String() != "s" || !strings.HasPrefix(v.Value().(string), "wayup_") {
		return "", dbus.MakeFailedError(fmt.Errorf("session token missing"))
	}
	return p.response(0, map[string]dbus.Variant{"session_handle": dbus.MakeVariant("/org/freedesktop/portal/desktop/session/test/one")})
}
func (p *fakeScreenCast) SelectSources(_ dbus.ObjectPath, options map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	if options["multiple"].Value() != p.multiple || options["cursor_mode"].Value() != p.cursor {
		return "", dbus.MakeFailedError(fmt.Errorf("unexpected selection options"))
	}
	return p.response(0, map[string]dbus.Variant{})
}
func (p *fakeScreenCast) Start(_ dbus.ObjectPath, _ string, _ map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	if p.success {
		streams := []streamInfo{{ID: 42, Properties: map[string]dbus.Variant{"position": dbus.MakeVariant(struct{ X, Y int32 }{0, 0}), "size": dbus.MakeVariant(struct{ W, H int32 }{1280, 720})}}}
		if p.multiple {
			streams = append(streams, streamInfo{ID: 43, Properties: map[string]dbus.Variant{"position": dbus.MakeVariant(struct{ X, Y int32 }{1280, 0})}})
		}
		return p.response(0, map[string]dbus.Variant{"streams": dbus.MakeVariant(streams)})
	}
	return p.response(1, map[string]dbus.Variant{})
}
func (p *fakeScreenCast) OpenPipeWireRemote(_ dbus.ObjectPath, _ map[string]dbus.Variant) (dbus.UnixFD, *dbus.Error) {
	if p.closeOnOpen {
		p.conn.Emit("/org/freedesktop/portal/desktop/session/test/one", "org.freedesktop.portal.Session.Closed")
	}
	return p.fd, nil
}
func TestScreenCastCancellation(t *testing.T) {
	if os.Getenv("WAYUP_TEST_SCREENCAST_BUS") == "1" {
		conn, e := dbus.ConnectSessionBus()
		if e != nil {
			t.Fatal(e)
		}
		defer conn.Close()
		r, e := conn.RequestName(portalService, dbus.NameFlagDoNotQueue)
		if e != nil || r != dbus.RequestNameReplyPrimaryOwner {
			t.Fatal(r, e)
		}
		if e = conn.Export(&fakeScreenCast{conn: conn, cursor: 1}, portalPath, screencastInterface); e != nil {
			t.Fatal(e)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, e = CaptureFrames(ctx, ScreenCastOptions{})
		if e == nil || !strings.Contains(e.Error(), "response 1") {
			t.Fatalf("unexpected result %v", e)
		}
		return
	}
	if _, e := exec.LookPath("dbus-run-session"); e != nil {
		t.Skip("dbus-run-session unavailable")
	}
	cmd := exec.Command("dbus-run-session", "--", os.Args[0], "-test.run=^TestScreenCastCancellation$")
	cmd.Env = append(os.Environ(), "WAYUP_TEST_SCREENCAST_BUS=1")
	if output, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("private bus: %v\n%s", e, output)
	}
}

func TestScreenCastFrame(t *testing.T) {
	if os.Getenv("WAYUP_TEST_SCREENCAST_FRAME") == "1" {
		dir := t.TempDir()
		source := filepath.Join(dir, "input.png")
		f, e := os.Create(source)
		if e != nil {
			t.Fatal(e)
		}
		img := image.NewRGBA(image.Rect(0, 0, 2, 2))
		img.Set(0, 0, color.White)
		if e = png.Encode(f, img); e != nil {
			t.Fatal(e)
		}
		f.Close()
		program := filepath.Join(dir, "gst-launch-1.0")
		if e = os.WriteFile(program, []byte("#!/bin/sh\ncat \"$WAYUP_TEST_IMAGE\"\n"), 0700); e != nil {
			t.Fatal(e)
		}
		t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
		t.Setenv("WAYUP_TEST_IMAGE", source)
		conn, e := dbus.ConnectSessionBus()
		if e != nil {
			t.Fatal(e)
		}
		defer conn.Close()
		r, e := conn.RequestName(portalService, dbus.NameFlagDoNotQueue)
		if e != nil || r != dbus.RequestNameReplyPrimaryOwner {
			t.Fatal(r, e)
		}
		fd, e := os.Open("/dev/null")
		if e != nil {
			t.Fatal(e)
		}
		defer fd.Close()
		if e = conn.Export(&fakeScreenCast{conn: conn, success: true, multiple: true, cursor: 2, fd: dbus.UnixFD(fd.Fd())}, portalPath, screencastInterface); e != nil {
			t.Fatal(e)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		frames, e := CaptureFrames(ctx, ScreenCastOptions{Multiple: true, CursorMode: 2})
		if e == nil && len(frames) != 2 {
			t.Fatalf("frames: %d", len(frames))
		}
		if e == nil && (len(frames[0].LogicalSize) != 2 || frames[0].LogicalSize[0] != 1280 || len(frames[1].Position) != 2 || frames[1].Position[0] != 1280) {
			t.Fatalf("metadata: %#v", frames)
		}
		result := FrameInfo{}
		if len(frames) > 0 {
			result = frames[0].Info
		}
		if e != nil {
			t.Fatal(e)
		}
		if result.Width != 2 || result.Height != 2 || result.NonBlackPixels != 1 {
			t.Fatal(result)
		}
		return
	}
	if _, e := exec.LookPath("dbus-run-session"); e != nil {
		t.Skip("dbus-run-session unavailable")
	}
	cmd := exec.Command("dbus-run-session", "--", os.Args[0], "-test.run=^TestScreenCastFrame$")
	cmd.Env = append(os.Environ(), "WAYUP_TEST_SCREENCAST_FRAME=1")
	if output, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("private bus: %v\n%s", e, output)
	}
}

func TestScreenCastRevoked(t *testing.T) {
	if os.Getenv("WAYUP_TEST_SCREENCAST_REVOKED") == "1" {
		dir := t.TempDir()
		program := filepath.Join(dir, "gst-launch-1.0")
		if e := os.WriteFile(program, []byte("#!/bin/sh\nexec sleep 5\n"), 0700); e != nil {
			t.Fatal(e)
		}
		t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
		conn, e := dbus.ConnectSessionBus()
		if e != nil {
			t.Fatal(e)
		}
		defer conn.Close()
		r, e := conn.RequestName(portalService, dbus.NameFlagDoNotQueue)
		if e != nil || r != dbus.RequestNameReplyPrimaryOwner {
			t.Fatal(r, e)
		}
		fd, e := os.Open("/dev/null")
		if e != nil {
			t.Fatal(e)
		}
		defer fd.Close()
		if e = conn.Export(&fakeScreenCast{conn: conn, success: true, cursor: 1, closeOnOpen: true, fd: dbus.UnixFD(fd.Fd())}, portalPath, screencastInterface); e != nil {
			t.Fatal(e)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, e = CaptureFrames(ctx, ScreenCastOptions{})
		if !errors.Is(e, ErrSessionClosed) {
			t.Fatalf("expected revocation, got %v", e)
		}
		return
	}
	if _, e := exec.LookPath("dbus-run-session"); e != nil {
		t.Skip("dbus-run-session unavailable")
	}
	cmd := exec.Command("dbus-run-session", "--", os.Args[0], "-test.run=^TestScreenCastRevoked$")
	cmd.Env = append(os.Environ(), "WAYUP_TEST_SCREENCAST_REVOKED=1")
	if output, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("private bus: %v\n%s", e, output)
	}
}

func TestScreenCastRejectsUnsupportedCursor(t *testing.T) {
	_, e := CaptureFrames(context.Background(), ScreenCastOptions{CursorMode: 3})
	if e == nil {
		t.Fatal("accepted unsupported cursor mode")
	}
}
func TestFrameBufferLimit(t *testing.T) {
	b := boundedBuffer{limit: 3}
	if _, e := b.Write([]byte("123")); e != nil {
		t.Fatal(e)
	}
	if _, e := b.Write([]byte("4")); e == nil {
		t.Fatal("accepted frame exceeding bound")
	}
}
