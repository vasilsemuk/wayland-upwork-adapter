package desktop

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

type fakeOpener struct {
	bus    *dbus.Conn
	code   uint32
	silent bool
}

func (f *fakeOpener) OpenURI(parent, uri string, opts map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	if parent != "" || uri != "https://www.upwork.com/?state=TEST_NOT_REAL" {
		return "", dbus.MakeFailedError(errors.New("unexpected request"))
	}
	token, ok := opts["handle_token"].Value().(string)
	if !ok {
		return "", dbus.MakeFailedError(errors.New("missing request token"))
	}
	p := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/test/" + token)
	if !f.silent {
		go func() {
			time.Sleep(10 * time.Millisecond)
			f.bus.Emit(p, "org.freedesktop.portal.Request.Response", f.code, map[string]dbus.Variant{})
		}()
	}
	return p, nil
}
func TestBrowserPortal(t *testing.T) {
	if os.Getenv("WAYUP_BROWSER_TEST_BUS") == "1" {
		bus, e := dbus.ConnectSessionBus()
		if e != nil {
			t.Fatal(e)
		}
		defer bus.Close()
		if _, e = bus.RequestName("org.freedesktop.portal.Desktop", dbus.NameFlagDoNotQueue); e != nil {
			t.Fatal(e)
		}
		for _, tc := range []struct {
			name   string
			code   uint32
			silent bool
		}{{"accepted", 0, false}, {"denied", 1, false}, {"timeout", 0, true}} {
			t.Run(tc.name, func(t *testing.T) {
				if e := bus.Export(&fakeOpener{bus: bus, code: tc.code, silent: tc.silent}, "/org/freedesktop/portal/desktop", "org.freedesktop.portal.OpenURI"); e != nil {
					t.Fatal(e)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
				defer cancel()
				e := OpenBrowser(ctx, os.Getenv("DBUS_SESSION_BUS_ADDRESS"), "https://www.upwork.com/?state=TEST_NOT_REAL")
				if (e == nil) != (tc.code == 0 && !tc.silent) {
					t.Fatalf("unexpected result %v", e)
				}
				if e != nil && strings.Contains(e.Error(), "TEST_NOT_REAL") {
					t.Fatal("URI leaked in error")
				}
			})
		}
		return
	}
	if _, e := exec.LookPath("dbus-run-session"); e != nil {
		t.Skip("dbus-run-session missing")
	}
	cmd := exec.Command("dbus-run-session", "--", os.Args[0], "-test.run=^TestBrowserPortal$")
	cmd.Env = append(os.Environ(), "WAYUP_BROWSER_TEST_BUS=1")
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("private bus: %v %s", e, out)
	}
}
func TestRejectUnsafeBrowserLinks(t *testing.T) {
	for _, uri := range []string{"file:///etc/passwd", "upwork://www.upwork.com/", "https://user:secret@example.com/", "not-url"} {
		if e := OpenBrowser(context.Background(), "", uri); e == nil || strings.Contains(e.Error(), uri) {
			t.Fatal("unsafe URI or URI error leakage")
		}
	}
}
