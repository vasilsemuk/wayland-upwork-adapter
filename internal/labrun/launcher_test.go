package labrun

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestConnectedLauncherUsesPrivateDconfCache(t *testing.T) {
	root, e := os.MkdirTemp("", "wayup-launch-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(root)
	for _, dir := range []string{"copy", "bin", "runtime/dconf", "connection/desktop-tmp"} {
		if e = os.MkdirAll(filepath.Join(root, dir), 0700); e != nil {
			t.Fatal(e)
		}
	}
	write := func(name, value string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(root, name), []byte(value), 0700); e != nil {
			t.Fatal(e)
		}
	}
	write("copy/helper", "#!/bin/sh\nexit 0\n")
	write("copy/wayup", "#!/bin/sh\nexit 0\n")
	write("copy/manifest.json", `{"connected":true,"diagnostic":false}`)
	write("bin/hyprctl", "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$WAYUP_TEST_WINDOW_ARGS\"\n")
	windowArgs := filepath.Join(root, "window-args")
	t.Setenv("WAYUP_TEST_WINDOW_ARGS", windowArgs)
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "fixture")
	write("bin/node", "#!/bin/sh\nexit 0\n") // Fixture verifier, no application runs.
	write("bin/bwrap", "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$WAYUP_TEST_LAUNCH_ARGS\"\n")
	write("runtime/dconf/user", "host cache unchanged")
	socket := filepath.Join(root, "connection", "capture.sock")
	listener, e := net.Listen("unix", socket)
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	t.Setenv("PATH", filepath.Join(root, "bin")+":"+os.Getenv("PATH"))
	t.Setenv("HOME", root)
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(root, "runtime"))
	t.Setenv("WAYUP_HOST_BUS_ADDRESS", "unix:path=/test/bus")
	argsFile := filepath.Join(root, "args")
	t.Setenv("WAYUP_TEST_LAUNCH_ARGS", argsFile)
	script, e := filepath.Abs("../../tools/upwork-lab/run-connected.sh")
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(script, filepath.Join(root, "copy"), filepath.Join(root, "copy", "helper"), socket)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("launcher: %v %s", e, out)
	}
	windowRule, e := os.ReadFile(windowArgs)
	if e != nil {
		t.Fatal(e)
	}
	if strings.HasPrefix(string(windowRule), "eval\n--") {
		t.Fatal("Lua passed as a hyprctl option rather than eval code")
	}
	if !strings.Contains(string(windowRule), "^(Upwork|upwork)$") || !strings.Contains(string(windowRule), "float = true") {
		t.Fatal("Upwork-specific floating rule missing")
	}
	raw, e := os.ReadFile(argsFile)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(raw), "dbus-run-session") || !strings.Contains(string(raw), "--setenv\nDBUS_SESSION_BUS_ADDRESS\nunix:path=/test/bus\n") {
		t.Fatal("connected copy must reuse the desktop bus without starting duplicate portals")
	}
	want := "--bind\n" + filepath.Join(root, "connection", "desktop-tmp", "dconf") + "\n" + filepath.Join(root, "runtime", "dconf") + "\n"
	if !strings.Contains(string(raw), want) {
		t.Fatal("missing private dconf mount")
	}
	broad := "--bind\n" + filepath.Join(root, "runtime") + "\n" + filepath.Join(root, "runtime") + "\n"
	if strings.Contains(string(raw), broad) {
		t.Fatal("entire runtime made writable")
	}
	data, _ := os.ReadFile(filepath.Join(root, "runtime", "dconf", "user"))
	if string(data) != "host cache unchanged" {
		t.Fatal("host dconf cache changed")
	}
}

func TestPrivateRuntimeCacheWritableUnderReadOnlyRoot(t *testing.T) {
	if os.Getenv("WAYUP_SKIP_BWRAP_INTEGRATION") == "1" {
		t.Skip("bubblewrap kernel integration explicitly skipped on a restricted CI runner; launcher unit tests still run")
	}
	bwrap, e := exec.LookPath("bwrap")
	if e != nil {
		t.Skip("bubblewrap unavailable")
	}
	root := t.TempDir()
	cache := filepath.Join(root, "private-cache")
	target := filepath.Join(root, "host-cache")
	os.Mkdir(cache, 0700)
	os.Mkdir(target, 0700)
	os.WriteFile(filepath.Join(target, "user"), []byte("host sentinel"), 0600)
	cmd := exec.Command(bwrap, "--ro-bind", "/", "/", "--bind", cache, target, "--", "sh", "-c", `printf probe > "$WAYUP_TEST_CACHE/user"`)
	cmd.Env = append(os.Environ(), "WAYUP_TEST_CACHE="+target)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("private runtime mount: %v %s", e, out)
	}
	data, _ := os.ReadFile(filepath.Join(cache, "user"))
	if string(data) != "probe" {
		t.Fatal("private cache not writable")
	}
	original, _ := os.ReadFile(filepath.Join(target, "user"))
	if string(original) != "host sentinel" {
		t.Fatal("host cache was overwritten")
	}
}

func TestInstalledLauncherPreservesProfile(t *testing.T) {
	for _, mode := range []string{"verified", "mismatch", "adapter", "launch", "active"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			for _, dir := range []string{"bin", "lib/wayup/upwork-lab", "copy/profile"} {
				if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
					t.Fatal(err)
				}
			}
			write := func(name, value string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(root, name), []byte(value), 0700); err != nil {
					t.Fatal(err)
				}
			}
			script, err := os.ReadFile("../../tools/wayup-upwork")
			if err != nil {
				t.Fatal(err)
			}
			write("bin/wayup-upwork", string(script))
			write("bin/node", "#!/bin/sh\n[ \"$WAYUP_TEST_VERIFY_MODE\" != mismatch ]\n")
			write("bin/wayup", "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$WAYUP_TEST_INSTALLED_ARGS\"\n")
			write("bin/wayup-frame-helper", "fixture helper")
			write("lib/wayup/upwork-lab/return-to-upwork.sh", "fixture callback")
			write("copy/profile/sentinel", "existing signed-in profile")
			write("copy/wayup", "previous executable")
			if mode == "active" {
				write("copy/active-desktop.json", `{"fixture":true}`)
			}
			argsFile := filepath.Join(root, "args")
			t.Setenv("PATH", filepath.Join(root, "bin")+":"+os.Getenv("PATH"))
			t.Setenv("WAYUP_TEST_VERIFY_MODE", mode)
			t.Setenv("WAYUP_TEST_INSTALLED_ARGS", argsFile)
			invoke := []string{filepath.Join(root, "copy")}
			if mode == "adapter" || mode == "launch" {
				invoke = append([]string{"--" + mode}, invoke...)
			}
			cmd := exec.Command(filepath.Join(root, "bin/wayup-upwork"), invoke...)
			output, err := cmd.CombinedOutput()
			if mode != "mismatch" && mode != "active" {
				if err != nil {
					t.Fatalf("installed launcher: %v %s", err, output)
				}
				args, err := os.ReadFile(argsFile)
				expected := "upwork\nrun\n--login-handler\n--tools-dir\n" + filepath.Join(root, "lib/wayup/upwork-lab")
				if mode == "adapter" {
					expected = "adapter\nstart\n--login-handler\n--tools-dir\n" + filepath.Join(root, "lib/wayup/upwork-lab")
				}
				if mode == "launch" {
					expected = "upwork\nlaunch\n" + filepath.Join(root, "copy") + "\n"
				}
				if err != nil || !strings.Contains(string(args), expected) {
					t.Fatalf("incorrect launch: %s %v", args, err)
				}
				if mode == "launch" {
					data, _ := os.ReadFile(filepath.Join(root, "copy/wayup"))
					if string(data) != "previous executable" {
						t.Fatal("launch-only command replaced an executable owned by the active adapter")
					}
				}
			} else {
				if err == nil {
					t.Fatal("ignored verifier failure")
				}
				data, _ := os.ReadFile(filepath.Join(root, "copy/wayup"))
				if string(data) != "previous executable" {
					t.Fatal("replaced copy after failed verification")
				}
				if _, err := os.Stat(argsFile); !os.IsNotExist(err) {
					t.Fatal("launched after verifier failure")
				}
			}
			data, err := os.ReadFile(filepath.Join(root, "copy/profile/sentinel"))
			if err != nil || string(data) != "existing signed-in profile" {
				t.Fatal("existing profile changed")
			}
		})
	}
}
