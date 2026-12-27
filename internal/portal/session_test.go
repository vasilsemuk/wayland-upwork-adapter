package portal

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

type countingCast struct {
	*fakeScreenCast
	creates, starts, opens atomic.Int32
}

func (f *countingCast) CreateSession(opts map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	f.creates.Add(1)
	return f.fakeScreenCast.CreateSession(opts)
}
func (f *countingCast) Start(s dbus.ObjectPath, parent string, opts map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	f.starts.Add(1)
	return f.fakeScreenCast.Start(s, parent, opts)
}
func (f *countingCast) OpenPipeWireRemote(s dbus.ObjectPath, opts map[string]dbus.Variant) (dbus.UnixFD, *dbus.Error) {
	f.opens.Add(1)
	return f.fakeScreenCast.OpenPipeWireRemote(s, opts)
}

func TestReusableScreenCastLease(t *testing.T) {
	if os.Getenv("WAYUP_LEASE_TEST") == "1" {
		bus, e := dbus.ConnectSessionBus()
		if e != nil {
			t.Fatal(e)
		}
		defer bus.Close()
		if _, e = bus.RequestName(portalService, dbus.NameFlagDoNotQueue); e != nil {
			t.Fatal(e)
		}
		fd, e := os.Open("/dev/null")
		if e != nil {
			t.Fatal(e)
		}
		defer fd.Close()
		fake := &countingCast{fakeScreenCast: &fakeScreenCast{conn: bus, success: true, cursor: 1, fd: dbus.UnixFD(fd.Fd())}}
		if e = bus.Export(fake, portalPath, screencastInterface); e != nil {
			t.Fatal(e)
		}
		dir := t.TempDir()
		pngFile := filepath.Join(dir, "image.png")
		os.WriteFile(pngFile, leasePNG(t), 0600)
		// One new process/PNG read for each Capture; no continuously repeating PNG.
		os.WriteFile(filepath.Join(dir, "gst-launch-1.0"), []byte("#!/bin/sh\ncat \"$WAYUP_LEASE_PNG\"\n"), 0700)
		t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
		t.Setenv("WAYUP_LEASE_PNG", pngFile)
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		lease, e := OpenScreenCast(ctx, ScreenCastOptions{})
		if e != nil {
			t.Fatal(e)
		}
		defer lease.Close()
		if fake.opens.Load() != 0 {
			t.Fatal("opened PipeWire before request")
		}
		for i := 0; i < 3; i++ {
			frames, e := lease.Capture(ctx)
			if e != nil || len(frames) != 1 {
				t.Fatalf("request %d: %v", i, e)
			}
		}
		if fake.creates.Load() != 1 || fake.starts.Load() != 1 || fake.opens.Load() != 3 {
			t.Fatalf("incorrect lifecycle counts: create=%d start=%d remote=%d", fake.creates.Load(), fake.starts.Load(), fake.opens.Load())
		}
		// A failed new capture must not return any preceding successful frame.
		os.WriteFile(pngFile, []byte("invalid PNG"), 0600)
		if frames, e := lease.Capture(ctx); e == nil || len(frames) != 0 {
			t.Fatal("bad capture fell back to cached image")
		}
		os.WriteFile(pngFile, leasePNG(t), 0600)
		if _, e = lease.Capture(ctx); e != nil {
			t.Fatalf("valid request after transient failure: %v", e)
		}
		if fake.opens.Load() != 5 {
			t.Fatal("missing new remotes after transient failure")
		}
		if e = bus.Emit("/org/freedesktop/portal/desktop/session/test/one", "org.freedesktop.portal.Session.Closed"); e != nil {
			t.Fatal(e)
		}
		select {
		case <-lease.Done():
		case <-time.After(time.Second):
			t.Fatal("revocation not observed")
		}
		if !errors.Is(lease.Err(), ErrSessionClosed) {
			t.Fatalf("invalid observable session state: %v", lease.Err())
		}
		if _, e = lease.Capture(ctx); !errors.Is(e, ErrSessionClosed) {
			t.Fatalf("capture after closure: %v", e)
		}
		if fake.opens.Load() != 5 {
			t.Fatal("revoked lease opened another remote")
		}
		return
	}
	if _, e := exec.LookPath("dbus-run-session"); e != nil {
		t.Skip("dbus-run-session missing")
	}
	cmd := exec.Command("dbus-run-session", "--", os.Args[0], "-test.run=^TestReusableScreenCastLease$")
	cmd.Env = append(os.Environ(), "WAYUP_LEASE_TEST=1")
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("lease test: %v %s", e, out)
	}
}

func leasePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	img.Set(0, 0, color.White)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
