package cli

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/godbus/dbus/v5"
)

type checkPortal struct{ sources atomic.Uint32 }

func (p *checkPortal) Get(iface, property string) (dbus.Variant, *dbus.Error) {
	switch iface + "." + property {
	case "org.freedesktop.portal.ScreenCast.AvailableSourceTypes":
		return dbus.MakeVariant(p.sources.Load()), nil
	case "org.freedesktop.portal.ScreenCast.AvailableCursorModes":
		return dbus.MakeVariant(uint32(1)), nil
	case "org.freedesktop.portal.OpenURI.version":
		return dbus.MakeVariant(uint32(1)), nil
	}
	return dbus.Variant{}, dbus.MakeFailedError(fmt.Errorf("unexpected property request"))
}

func TestCompatibilityCheckReportsBlockingFailures(t *testing.T) {
	if os.Getenv("WAYUP_CHECK_TEST_BUS") != "1" {
		bus, err := exec.LookPath("dbus-run-session")
		if err != nil {
			t.Skip("dbus-run-session required for private portal checks")
		}
		cmd := exec.Command(bus, "--", os.Args[0], "-test.run=^TestCompatibilityCheckReportsBlockingFailures$")
		cmd.Env = append(os.Environ(), "WAYUP_CHECK_TEST_BUS=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("private check: %v\n%s", err, output)
		}
		return
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if reply, err := conn.RequestName("org.freedesktop.portal.Desktop", dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(reply, err)
	}
	portal := &checkPortal{}
	if err = conn.Export(portal, "/org/freedesktop/portal/desktop", "org.freedesktop.DBus.Properties"); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"healthy", "missing-plugin", "unknown-build", "no-monitor-portal", "wrong-session", "not-prepared", "session-record"} {
		t.Run(mode, func(t *testing.T) {
			root, err := os.MkdirTemp("", "wup-check-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(root)
			runtime, copyDir, tools := filepath.Join(root, "runtime"), filepath.Join(root, "copy"), filepath.Join(root, "tools")
			for _, dir := range []string{runtime, copyDir, tools, filepath.Join(runtime, "hypr", "fixture")} {
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"wayland-1", "pipewire-0", "hypr/fixture/.socket2.sock"} {
				listener, err := net.Listen("unix", filepath.Join(runtime, name))
				if err != nil {
					t.Fatal(err)
				}
				defer listener.Close()
			}
			write := func(name, value string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(root, name), []byte(value), 0700); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"bwrap", "gst-launch-1.0", "hyprctl", "xdg-mime", "systemctl", "copy/wayup", "copy/helper"} {
				write(name, "#!/bin/sh\nexit 0\n")
			}
			write("gst-inspect-1.0", "#!/bin/sh\n[ \"${WAYUP_CHECK_PLUGIN_FAIL:-}\" != \"$1\" ]\n")
			if mode == "session-record" {
				write("copy/active-desktop.json", `{"fixture":true}`)
			}
			write("node", `#!/bin/sh
if [ "$WAYUP_CHECK_NODE_FAIL" = 1 ]; then echo 'ASAR fingerprint mismatch' >&2; exit 1; fi
if [ "$1" = -e ]; then
 printf '%s\n' '{"version":"5.8.0.35","electron":"18.3.15","validation":"fixture only"}'
else
 printf '%s\n' 'verified fixture copy'
fi
`)
			t.Setenv("PATH", root+":"+os.Getenv("PATH"))
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
			t.Setenv("XDG_RUNTIME_DIR", runtime)
			t.Setenv("WAYLAND_DISPLAY", "wayland-1")
			t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "fixture")
			t.Setenv("XDG_SESSION_TYPE", "wayland")
			t.Setenv("WAYUP_CHECK_NODE_FAIL", "0")
			t.Setenv("WAYUP_CHECK_PLUGIN_FAIL", "")
			portal.sources.Store(1)
			switch mode {
			case "missing-plugin":
				t.Setenv("WAYUP_CHECK_PLUGIN_FAIL", "pipewiresrc")
			case "unknown-build":
				t.Setenv("WAYUP_CHECK_NODE_FAIL", "1")
			case "no-monitor-portal":
				portal.sources.Store(0)
			case "wrong-session":
				t.Setenv("XDG_SESSION_TYPE", "x11")
			}
			rootCmd := NewRoot()
			var output bytes.Buffer
			rootCmd.SetOut(&output)
			selectedCopy := copyDir
			if mode == "not-prepared" {
				selectedCopy = filepath.Join(root, "not-prepared")
			}
			rootCmd.SetArgs([]string{"check", "--copy", selectedCopy, "--tools-dir", tools})
			err = rootCmd.ExecuteContext(context.Background())
			shouldFail := (mode != "healthy" && mode != "not-prepared" && mode != "session-record") || os.Geteuid() == 0
			if (err != nil) != shouldFail {
				t.Fatalf("%s: %v\n%s", mode, err, &output)
			}
			for _, text := range []string{"Runtime validation", "Work Diary", "Result:", "[PASS] Browser portal"} {
				if !strings.Contains(output.String(), text) {
					t.Fatalf("missing %q: %s", text, &output)
				}
			}
			if mode != "healthy" && mode != "not-prepared" && mode != "session-record" && !strings.Contains(output.String(), "[FAIL]") {
				t.Fatalf("blocking failure not identified: %s", &output)
			}
			if mode == "not-prepared" && os.Geteuid() != 0 && !strings.Contains(output.String(), "Prepare first:") {
				t.Fatalf("missing setup guidance: %s", &output)
			}
			if mode == "session-record" && !strings.Contains(output.String(), "[WARN] Adapter session") {
				t.Fatalf("missing session guidance: %s", &output)
			}
			if mode == "unknown-build" && !strings.Contains(output.String(), "fingerprint mismatch") {
				t.Fatalf("unknown build was not reported: %s", &output)
			}
		})
	}
}
