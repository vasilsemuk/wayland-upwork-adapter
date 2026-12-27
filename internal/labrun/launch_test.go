package labrun

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type readyLog struct {
	ready           chan struct{}
	once            sync.Once
	unavailable     chan struct{}
	unavailableOnce sync.Once
}

func (w *readyLog) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("adapter ready; waiting for Upwork launch")) {
		w.once.Do(func() { close(w.ready) })
	}
	if w.unavailable != nil && bytes.Contains(p, []byte("capture unavailable")) {
		w.unavailableOnce.Do(func() { close(w.unavailable) })
	}
	return len(p), nil
}

func TestCaptureLossNotifiesSupervisor(t *testing.T) {
	for _, mode := range []string{"before-launch", "portal-closed", "service-exited"} {
		t.Run(mode, func(t *testing.T) {
			root, err := os.MkdirTemp("", "wayup-loss-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(root)
			copyDir, runtimeDir := filepath.Join(root, "copy"), filepath.Join(root, "runtime")
			for _, dir := range []string{copyDir, runtimeDir} {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			write := func(name, data string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write("copy/manifest.json", `{"connected":true,"diagnostic":false}`)
			write("copy/helper", "#!/bin/sh\nexit 0\n")
			write("node", "#!/bin/sh\nexit 0\n")
			write("wayup", "#!/bin/sh\nexec \"$WAYUP_FIXTURE_BINARY\" -test.run=^TestLabRunChild$\n")
			write("run-connected.sh", "#!/bin/sh\nprintf started > \"$WAYUP_APP_MARKER\"\nsleep 30 & wait\n")
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", root+":"+os.Getenv("PATH"))
			t.Setenv("WAYUP_FIXTURE_BINARY", exe)
			t.Setenv("WAYUP_FIXTURE_RUNTIME", runtimeDir)
			t.Setenv("WAYUP_RUN_FIXTURE", "1")
			t.Setenv("WAYUP_FIXTURE_LOSS_TRIGGER", filepath.Join(root, "loss"))
			t.Setenv("WAYUP_APP_MARKER", filepath.Join(root, "started"))
			if mode == "service-exited" {
				t.Setenv("WAYUP_FIXTURE_EXIT_AFTER_LOSS", "1")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			logger := &readyLog{ready: make(chan struct{}), unavailable: make(chan struct{})}
			done := make(chan error, 1)
			finished := make(chan struct{})
			go func() {
				defer close(finished)
				done <- runConnected(ctx, Options{Lab: copyDir, Tools: root, Wayup: filepath.Join(root, "wayup"), ConsentTimeout: time.Second, WaitForLaunch: true, Out: io.Discard, Err: logger}, func() error { return nil })
			}()
			defer func() {
				cancel()
				select {
				case <-finished:
				case <-time.After(5 * time.Second):
					t.Error("adapter leaked after test")
				}
			}()
			select {
			case <-logger.ready:
			case err := <-done:
				t.Fatalf("early exit: %v", err)
			case <-ctx.Done():
				t.Fatal("adapter did not become ready")
			}
			if mode != "before-launch" {
				if err := LaunchUpwork(ctx, copyDir); err != nil {
					t.Fatal(err)
				}
			}
			write("loss", "trigger")
			if mode == "before-launch" {
				select {
				case err := <-done:
					if err == nil {
						t.Fatal("capture loss not reported as an error")
					}
				case <-time.After(3 * time.Second):
					t.Fatal("adapter kept waiting after capture authorization was lost")
				}
				if _, err := os.Stat(filepath.Join(root, "started")); !os.IsNotExist(err) {
					t.Fatal("application started after capture loss")
				}
				return
			}
			select {
			case <-logger.unavailable:
			case err := <-done:
				t.Fatalf("application was stopped automatically after capture loss: %v", err)
			case <-time.After(3 * time.Second):
				t.Fatal("supervisor did not report capture unavailable")
			}
			select {
			case err := <-done:
				t.Fatalf("application was stopped instead of awaiting a safe exit: %v", err)
			default:
			}
			cancel()
			select {
			case <-done:
			case <-time.After(4 * time.Second):
				t.Fatal("adapter failed to stop")
			}
		})
	}
}

func TestAdapterWaitsAndValidatesBeforeLaunch(t *testing.T) {
	for _, mode := range []string{"success", "cancel", "closed-capture", "other-instance", "version-change", "unsafe-socket"} {
		t.Run(mode, func(t *testing.T) {
			root, err := os.MkdirTemp("", "wayup-step-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(root)
			runtime, copyDir := filepath.Join(root, "runtime"), filepath.Join(root, "copy")
			for _, dir := range []string{runtime, copyDir} {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			write := func(name, text string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write("copy/manifest.json", `{"connected":true,"diagnostic":false}`)
			write("copy/helper", "#!/bin/sh\nexit 0\n")
			write("node", "#!/bin/sh\n[ ! -f \"$WAYUP_FAIL_VERIFY\" ]\n")
			write("wayup", "#!/bin/sh\nexec \"$WAYUP_FIXTURE_BINARY\" -test.run=^TestLabRunChild$\n")
			write("run-connected.sh", "#!/bin/sh\n[ -S \"$3\" ] || exit 8\nprintf 'started\\n' >> \"$WAYUP_APP_MARKER\"\n")
			binary, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(root, "app-started")
			t.Setenv("PATH", root+":"+os.Getenv("PATH"))
			t.Setenv("WAYUP_FIXTURE_BINARY", binary)
			t.Setenv("WAYUP_FIXTURE_RUNTIME", runtime)
			t.Setenv("WAYUP_RUN_FIXTURE", "1")
			t.Setenv("WAYUP_FAIL_VERIFY", filepath.Join(root, "verify-failed"))
			t.Setenv("WAYUP_APP_MARKER", marker)
			if mode == "closed-capture" {
				t.Setenv("WAYUP_FIXTURE_CAPTURE_LOSS", "1")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			var checks atomic.Int32
			check := func() error {
				if checks.Add(1) > 1 && mode == "other-instance" {
					return errors.New("another Upwork started")
				}
				return nil
			}
			logger := &readyLog{ready: make(chan struct{})}
			done := make(chan error, 1)
			go func() {
				done <- runConnected(ctx, Options{Lab: copyDir, Tools: root, Wayup: filepath.Join(root, "wayup"), ConsentTimeout: time.Second, WaitForLaunch: true, Out: io.Discard, Err: logger}, check)
			}()
			// Cancellation always runs before cleanup, including failed assertions.
			defer func() { cancel() }()
			select {
			case <-logger.ready:
			case err := <-done:
				t.Fatalf("adapter exited before ready: %v", err)
			case <-ctx.Done():
				t.Fatal("adapter did not become ready")
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatal("application started before explicit request")
			}
			if _, err := readDesktop(copyDir); err == nil {
				t.Fatal("browser callback accepted before an Upwork singleton exists")
			}
			if mode == "cancel" {
				cancel()
			} else {
				state, err := readDesktopSession(copyDir, false)
				if err != nil {
					t.Fatal(err)
				}
				socket := filepath.Join(filepath.Dir(state.Socket), "launch.sock")
				info, err := os.Stat(socket)
				if err != nil || info.Mode().Perm() != 0600 {
					t.Fatalf("launch permissions: %v %v", info, err)
				}
				if mode == "version-change" {
					write("verify-failed", "1")
				}
				if mode == "unsafe-socket" {
					if err := os.Chmod(socket, 0666); err != nil {
						t.Fatal(err)
					}
				}
				err = LaunchUpwork(ctx, copyDir)
				if (mode == "success") != (err == nil) {
					t.Fatalf("launch %s: %v", mode, err)
				}
				if mode == "unsafe-socket" {
					cancel()
				}
			}
			select {
			case err := <-done:
				if (mode == "success") != (err == nil) {
					t.Fatalf("adapter %s: %v", mode, err)
				}
			case <-ctx.Done():
				if mode != "cancel" && mode != "unsafe-socket" {
					t.Fatal("adapter did not finish")
				}
				select {
				case <-done:
				case <-time.After(2 * time.Second):
					t.Fatal("canceled adapter did not stop")
				}
			}
			app, err := os.ReadFile(marker)
			if mode == "success" {
				if err != nil || string(app) != "started\n" {
					t.Fatalf("application not started exactly once: %q %v", app, err)
				}
			} else if !os.IsNotExist(err) {
				t.Fatal("application started after failed validation")
			}
			entries, err := os.ReadDir(runtime)
			if err != nil || len(entries) != 0 {
				t.Fatalf("runtime not cleaned: %v %v", entries, err)
			}
			if err := LaunchUpwork(context.Background(), copyDir); err == nil {
				t.Fatal("launch accepted without a live adapter")
			}
		})
	}
}

func TestLaunchGateCancellationAndMalformedRequest(t *testing.T) {
	root, err := os.MkdirTemp("", "wayup-gate-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	gate, err := openLaunchGate(filepath.Join(root, "capture.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		conn, err := gate.Wait(ctx)
		if conn != nil {
			conn.Close()
		}
		done <- err
	}()
	conn, err := net.Dial("unix", filepath.Join(root, "launch.sock"))
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(conn, "not-launch\n")
	conn.Close()
	// Leave a client connected without a newline. Cancellation must interrupt
	// both Accept and the in-flight request, rather than waiting on its deadline.
	idle, err := net.Dial("unix", filepath.Join(root, "launch.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("launch waiter ignored cancellation")
	}
}
