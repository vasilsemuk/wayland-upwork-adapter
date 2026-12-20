package labrun

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowserCallbackForwarding(t *testing.T) {
	lab := t.TempDir()
	runtime := t.TempDir()
	if e := os.Chmod(runtime, 0700); e != nil {
		t.Fatal(e)
	}
	scripts := t.TempDir()
	listener, e := net.Listen("unix", filepath.Join(runtime, "capture.sock"))
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	cleanup, e := publishDesktop(lab, scripts, listener.Addr().String(), "unix:path=/test/bus")
	if e != nil {
		t.Fatal(e)
	}
	defer cleanup()
	// Simulate Electron's native endpoint. No actual Upwork process or auth flow.
	native, e := net.Listen("unix", filepath.Join(runtime, "desktop-tmp", "SingletonSocket"))
	if e != nil {
		t.Fatal(e)
	}
	defer native.Close()
	userData := filepath.Join(lab, "profile", ".Upwork", "Upwork", "UserData")
	os.MkdirAll(userData, 0700)
	if e = os.Symlink("/tmp/SingletonSocket", filepath.Join(userData, "SingletonSocket")); e != nil {
		t.Fatal(e)
	}
	script := `#!/bin/sh
set -eu
[ "$#" -eq 5 ]
[ "$4" = --callback ]
[ "$5" = 'upwork://www.upwork.com/test?state=TEST_NOT_REAL' ]
[ "$WAYUP_HOST_BUS_ADDRESS" = unix:path=/test/bus ]
`
	if e = os.WriteFile(filepath.Join(scripts, "run-connected.sh"), []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	if e = ReturnToUpwork(context.Background(), lab, "upwork://www.upwork.com/test?state=TEST_NOT_REAL"); e != nil {
		t.Fatal(e)
	}
	status, err := os.ReadFile(filepath.Join(lab, "browser-return-status.json"))
	if err != nil || !strings.Contains(string(status), "native-command-exited") || strings.Contains(string(status), "TEST_NOT_REAL") {
		t.Fatal("callback metadata missing or URI leaked")
	}
	if e = os.Chmod(filepath.Join(lab, "active-desktop.json"), 0644); e != nil {
		t.Fatal(e)
	}
	if _, e = readDesktop(lab); e == nil {
		t.Fatal("public descriptor accepted")
	}
}
func TestRejectInvalidAndStaleCallbacks(t *testing.T) {
	for _, uri := range []string{"https://www.upwork.com/?secret=TEST_NOT_REAL", "upwork://evil.example/", "upwork://user:secret@www.upwork.com/", "not-url"} {
		e := ReturnToUpwork(context.Background(), t.TempDir(), uri)
		if e == nil || strings.Contains(e.Error(), uri) || strings.Contains(e.Error(), "TEST_NOT_REAL") {
			t.Fatal("unsafe callback or URI leakage")
		}
	}
	if e := ReturnToUpwork(context.Background(), t.TempDir(), "upwork://www.upwork.com/test"); e == nil {
		t.Fatal("inactive session accepted")
	}
}
