package frameipc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type sourceFunc func(context.Context) (Frame, error)

func (f sourceFunc) Capture(ctx context.Context) (Frame, error) { return f(ctx) }
func imageBytes(t *testing.T, black bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 10, 8))
	if !black {
		for y := 0; y < 8; y++ {
			for x := 0; x < 10; x++ {
				img.Set(x, y, color.RGBA{R: 220, G: 32, B: 18, A: 255})
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func testServer(t *testing.T, source Source, change func(*Server)) *Server {
	t.Helper()
	// AF_UNIX paths are limited to 108 bytes; Go's nested test names can
	// exceed that even when the real XDG runtime path is short.
	dir, err := os.MkdirTemp("", "wayup-ipc-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(dir); err != nil {
			t.Error(err)
		}
	})
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := Listen(dir, source, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(s)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("server did not stop")
		}
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}
func TestRequestCapture(t *testing.T) {
	png := imageBytes(t, false)
	var calls atomic.Int32
	s := testServer(t, sourceFunc(func(context.Context) (Frame, error) {
		calls.Add(1)
		now := time.Now()
		return Frame{PNG: png, Started: now, Finished: now, Position: []int32{1920, 0}, LogicalSize: []int32{10, 8}}, nil
	}), nil)
	si, err := os.Stat(s.Path())
	if err != nil || si.Mode().Perm() != 0600 {
		t.Fatalf("socket mode: %v %v", si, err)
	}
	di, err := os.Stat(filepath.Dir(s.Path()))
	if err != nil || di.Mode().Perm() != 0700 {
		t.Fatalf("dir mode: %v %v", di, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	response, err := Capture(ctx, s.Path(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || response.Snapshot.Width != 10 || response.Snapshot.Height != 8 || len(response.Snapshot.Blob) == 0 || len(response.Position) != 2 || response.Position[0] != 1920 {
		t.Fatalf("bad response: %#v", response)
	}
	if response.TimestampBasis == "" || response.Monitor == "" {
		t.Fatal("missing limitation metadata")
	}
	entries, err := os.ReadDir(filepath.Dir(s.Path()))
	if err != nil || len(entries) != 1 || entries[0].Name() != "capture.sock" {
		t.Fatalf("unexpected runtime artifacts: %v %v", entries, err)
	}
}
func TestRejectUnavailableStaleInvalidAndBlack(t *testing.T) {
	good := imageBytes(t, false)
	black := imageBytes(t, true)
	now := time.Now()
	for _, tc := range []struct {
		name  string
		frame Frame
		err   error
		want  string
	}{
		{name: "unavailable", err: errors.New("denied"), want: "denied"},
		{name: "no frame", frame: Frame{Started: now, Finished: now}, want: "PNG size"},
		{name: "stale", frame: Frame{PNG: good, Started: now.Add(-time.Hour), Finished: now.Add(-time.Hour)}, want: "too old"},
		{name: "invalid", frame: Frame{PNG: []byte("not png"), Started: now, Finished: now}, want: "invalid PNG"},
		{name: "black", frame: Frame{PNG: black, Started: now, Finished: now}, want: "black or transparent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t, sourceFunc(func(context.Context) (Frame, error) { return tc.frame, tc.err }), nil)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			r, e := Capture(ctx, s.Path(), time.Minute)
			if e == nil || !strings.Contains(e.Error(), tc.want) || r.Snapshot != nil {
				t.Fatalf("got %#v, %v", r, e)
			}
		})
	}
}
func TestPrivateSocketAndPeerValidation(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	_, err := Listen(dir, sourceFunc(func(context.Context) (Frame, error) { return Frame{}, nil }), time.Minute)
	if err == nil {
		t.Fatal("accepted public runtime directory")
	}
	var called atomic.Int32
	s := testServer(t, sourceFunc(func(context.Context) (Frame, error) { called.Add(1); return Frame{}, nil }), func(s *Server) { s.checkPeer = func(*net.UnixConn) error { return errors.New("wrong uid") } })
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err = Capture(ctx, s.Path(), time.Minute); err == nil {
		t.Fatal("accepted unauthorized peer")
	}
	if called.Load() != 0 {
		t.Fatal("unauthorized peer initiated capture")
	}
}
func TestDisconnectCancelsCapture(t *testing.T) {
	entered := make(chan struct{})
	cancelled := make(chan struct{})
	s := testServer(t, sourceFunc(func(ctx context.Context) (Frame, error) {
		close(entered)
		<-ctx.Done()
		close(cancelled)
		return Frame{}, ctx.Err()
	}), nil)
	c, err := net.Dial("unix", s.Path())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Write([]byte("{\"op\":\"capture\",\"max_age_ms\":1000}\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("capture not started")
	}
	c.Close()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("capture not cancelled after disconnect")
	}
}

func TestMalformedAndOversizedRequests(t *testing.T) {
	var calls atomic.Int32
	s := testServer(t, sourceFunc(func(context.Context) (Frame, error) { calls.Add(1); return Frame{}, nil }), nil)
	for _, msg := range []string{"not-json\n", `{"op":"capture","max_age_ms":1000,"extra":true}` + "\n", strings.Repeat("a", maxRequest+1) + "\n"} {
		conn, err := net.DialTimeout("unix", s.Path(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		conn.SetDeadline(time.Now().Add(time.Second))
		if _, err = conn.Write([]byte(msg)); err != nil {
			conn.Close()
			t.Fatal(err)
		}
		var r Response
		err = json.NewDecoder(conn).Decode(&r)
		conn.Close()
		if err != nil || r.Error == "" {
			t.Fatalf("missing rejection: %#v %v", r, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("malformed request triggered a capture")
	}
}

func TestRejectInvalidCaptureTimes(t *testing.T) {
	now := time.Now()
	for _, frame := range []Frame{{}, {Started: now.Add(time.Second), Finished: now.Add(2 * time.Second)}, {Started: now, Finished: now.Add(-time.Second)}, {Started: now.Add(-2 * time.Minute), Finished: now.Add(-time.Minute)}} {
		if err := validateTime(frame, time.Minute, now); err == nil {
			t.Fatalf("accepted invalid times: %#v", frame)
		}
	}
}
