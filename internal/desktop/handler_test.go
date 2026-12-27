package desktop

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTemporaryLoginHandler(t *testing.T) {
	xdgMime, e := exec.LookPath("xdg-mime")
	if e != nil {
		t.Skip("xdg-mime unavailable")
	}
	for _, mode := range []string{"exact", "absent", "concurrent", "user_changed", "symlink", "symlink_atomic", "symlink_relative_atomic", "symlink_atomic_concurrent", "symlink_atomic_user_changed", "symlink_atomic_recovery", "recovery"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			config := filepath.Join(home, "config")
			data := filepath.Join(home, "data")
			lab := filepath.Join(home, "copy with spaces")
			os.MkdirAll(config, 0700)
			os.MkdirAll(lab, 0700)
			os.WriteFile(filepath.Join(lab, "wayup"), []byte("#!/bin/sh\nexit 0\n"), 0700)
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", config)
			t.Setenv("XDG_DATA_HOME", data)
			t.Setenv("XDG_CURRENT_DESKTOP", "Hyprland")
			t.Setenv("DESKTOP_SESSION", "Hyprland")
			t.Setenv("KDE_SESSION_VERSION", "")
			file := filepath.Join(config, "mimeapps.list")
			before := []byte("# original formatting\n[Default Applications]\nx-scheme-handler/upwork=upwork.desktop;\ntext/plain=editor.desktop;\n")
			if mode != "absent" {
				os.WriteFile(file, before, 0640)
			}
			linkText := ""
			if strings.HasPrefix(mode, "symlink") {
				if e := os.Rename(file, file+".target"); e != nil {
					t.Fatal(e)
				}
				linkText = file + ".target"
				if mode == "symlink_relative_atomic" {
					linkText = filepath.Base(file) + ".target"
				}
				if e := os.Symlink(linkText, file); e != nil {
					t.Fatal(e)
				}
			}
			if strings.HasPrefix(mode, "symlink") && strings.Contains(mode, "atomic") {
				// Older generic xdg-utils replaces mimeapps.list through rename, which
				// replaces the symlink rather than following it. Query the real backend.
				bin := filepath.Join(home, "bin")
				if e := os.Mkdir(bin, 0700); e != nil {
					t.Fatal(e)
				}
				wrapper := `#!/bin/sh
set -eu
if [ "$1" = default ]; then
 file="$XDG_CONFIG_HOME/mimeapps.list"
 sed "s|^x-scheme-handler/upwork=.*$|x-scheme-handler/upwork=$2|" "$file" > "$file.new"
 mv "$file.new" "$file"
else
 exec "$WAYUP_TEST_REAL_XDG_MIME" "$@"
fi
`
				if e := os.WriteFile(filepath.Join(bin, "xdg-mime"), []byte(wrapper), 0700); e != nil {
					t.Fatal(e)
				}
				t.Setenv("WAYUP_TEST_REAL_XDG_MIME", xdgMime)
				t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			}
			restore, e := InstallLoginHandler(context.Background(), lab, filepath.Join(lab, "wayup"))
			if e != nil {
				t.Fatal(e)
			}
			if linkText != "" {
				if link, e := os.Readlink(file); e != nil || link != linkText {
					t.Fatalf("registration replaced config symlink: %q %v", link, e)
				}
			}
			current, e := mimeCommand(context.Background(), "query", "default", upworkMIME)
			if e != nil || !strings.HasPrefix(current, "wayup-upwork-login-") {
				t.Fatalf("handler not selected: %q %v", current, e)
			}
			if mode == "exact" {
				if gio, e := exec.LookPath("gio"); e == nil {
					dest := filepath.Join(home, "argv")
					t.Setenv("WAYUP_TEST_HANDLER_ARGV", dest)
					os.WriteFile(filepath.Join(lab, "wayup"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$WAYUP_TEST_HANDLER_ARGV\"\n"), 0700)
					uri := "upwork://www.upwork.com/test?opaque=TEST_NOT_REAL"
					cmd := exec.Command(gio, "launch", filepath.Join(data, "applications", current), uri)
					if out, e := cmd.CombinedOutput(); e != nil {
						t.Fatalf("desktop launcher: %v %s", e, out)
					}
					deadline := time.Now().Add(time.Second)
					var got []byte
					for time.Now().Before(deadline) {
						got, _ = os.ReadFile(dest)
						if len(got) > 0 {
							break
						}
						time.Sleep(10 * time.Millisecond)
					}
					expected := "upwork-callback\n" + lab + "\n" + uri + "\n"
					if string(got) != expected {
						t.Fatalf("opaque callback argv mismatch: %q", got)
					}
				}
			}
			if mode == "concurrent" || mode == "symlink_atomic_concurrent" {
				b, _ := os.ReadFile(file)
				os.WriteFile(file, append(b, []byte("\n[Added Associations]\napplication/pdf=viewer.desktop;\n")...), 0640)
			}
			if mode == "user_changed" || mode == "symlink_atomic_user_changed" {
				os.WriteFile(file, []byte("[Default Applications]\nx-scheme-handler/upwork=other.desktop\n"), 0640)
			}
			if mode == "recovery" || mode == "symlink_atomic_recovery" {
				e = RestoreLoginHandler(lab)
			} else {
				e = restore()
			}
			if e != nil {
				t.Fatal(e)
			}
			after, e := os.ReadFile(file)
			switch mode {
			case "absent":
				if !os.IsNotExist(e) {
					t.Fatal("new MIME config was not removed")
				}
			case "concurrent", "symlink_atomic_concurrent":
				if !bytes.Contains(after, []byte("viewer.desktop")) || !bytes.Contains(after, []byte("x-scheme-handler/upwork=upwork.desktop;")) {
					t.Fatalf("concurrent edits lost: %s", after)
				}
			case "user_changed", "symlink_atomic_user_changed":
				if !bytes.Contains(after, []byte("other.desktop")) {
					t.Fatal("overwrote user-selected handler")
				}
			default:
				if !bytes.Equal(after, before) {
					t.Fatalf("original MIME bytes not restored: %q", after)
				}
			}
			if strings.HasPrefix(mode, "symlink") {
				s, e := os.Lstat(file)
				if e != nil || s.Mode()&os.ModeSymlink == 0 {
					t.Fatal("config symlink replaced")
				}
				if link, e := os.Readlink(file); e != nil || link != linkText {
					t.Fatalf("config link text changed: %q %v", link, e)
				}
				target, e := os.Stat(file)
				if e != nil || target.Mode().Perm() != 0640 {
					t.Fatalf("target permissions changed: %v %v", target, e)
				}
			}
			if _, e = os.Stat(filepath.Join(lab, handlerStateName)); !os.IsNotExist(e) {
				t.Fatal("recovery record not cleaned")
			}
			labEntries, e := os.ReadDir(lab)
			if e != nil {
				t.Fatal(e)
			}
			for _, entry := range labEntries {
				if strings.HasPrefix(entry.Name(), ".wayup-mime-update-") {
					t.Fatal("temporary MIME directory leaked")
				}
			}
			entries, _ := os.ReadDir(filepath.Join(data, "applications"))
			if len(entries) != 0 {
				t.Fatal("desktop entry leaked")
			}
		})
	}
}

func TestLoginDefaultPreservesChangesBeforeInstallation(t *testing.T) {
	for _, mode := range []string{"content", "appeared", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "mimeapps.list")
			before := []byte("[Default Applications]\nx-scheme-handler/upwork=original.desktop;\n")
			changed := []byte("[Default Applications]\nx-scheme-handler/upwork=user-choice.desktop;\n")
			state := handlerState{MimePath: file, Before: before, Installed: []byte("unused fixture"), Existed: mode != "appeared", Mode: 0600}
			if mode == "symlink" {
				target := filepath.Join(dir, "target")
				if e := os.WriteFile(target, before, 0600); e != nil {
					t.Fatal(e)
				}
				if e := os.Symlink(target, file); e != nil {
					t.Fatal(e)
				}
			} else if e := os.WriteFile(file, changed, 0600); e != nil {
				t.Fatal(e)
			}
			if e := installDefault(state); e == nil {
				t.Fatal("overwrote a concurrent configuration change")
			}
			after, e := os.ReadFile(file)
			if e != nil {
				t.Fatal(e)
			}
			want := changed
			if mode == "symlink" {
				want = before
				if _, e := os.Readlink(file); e != nil {
					t.Fatal("concurrent symlink replaced")
				}
			}
			if !bytes.Equal(after, want) {
				t.Fatal("concurrent configuration was modified")
			}
		})
	}
}

func TestRestoreLoginHandlerDefaultLists(t *testing.T) {
	const id = "wayup-upwork-login-test.desktop"
	for _, tc := range []struct{ name, current, want string }{
		{"fallback-added", id + ";fallback.desktop;", "upwork.desktop;fallback.desktop;"},
		{"user-changed-primary", "other.desktop;" + id + ";fallback.desktop;", "other.desktop;fallback.desktop;"},
		{"duplicate-entries", id + ";upwork.desktop;" + id + ";fallback.desktop;", "upwork.desktop;fallback.desktop;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "mimeapps.list")
			entry := filepath.Join(dir, id)
			prefix := "[Default Applications]\nx-scheme-handler/upwork="
			s := handlerState{DesktopID: id, DesktopPath: entry, MimePath: file, Existed: true, Mode: 0600,
				Before: []byte(prefix + "upwork.desktop;\n"), Installed: []byte(prefix + id + ";\n")}
			if err := saveHandlerState(dir, s, true); err != nil {
				t.Fatal(err)
			}
			for path, data := range map[string]string{file: prefix + tc.current + "\n# concurrent edit\n", entry: "[Desktop Entry]\n"} {
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := RestoreLoginHandler(dir); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(file)
			if err != nil || string(got) != prefix+tc.want+"\n# concurrent edit\n" {
				t.Fatalf("default list not restored safely: %q, %v", got, err)
			}
			for _, path := range []string{entry, filepath.Join(dir, handlerStateName)} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("recovery artifact retained: %s: %v", path, err)
				}
			}
		})
	}
}
