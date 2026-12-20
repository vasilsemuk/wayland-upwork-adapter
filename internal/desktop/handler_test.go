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
	if _, e := exec.LookPath("xdg-mime"); e != nil {
		t.Skip("xdg-mime unavailable")
	}
	for _, mode := range []string{"exact", "absent", "concurrent", "user_changed", "symlink", "recovery"} {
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
			if mode == "symlink" {
				os.Rename(file, file+".target")
				os.Symlink(file+".target", file)
			}
			restore, e := InstallLoginHandler(context.Background(), lab, filepath.Join(lab, "wayup"))
			if e != nil {
				t.Fatal(e)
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
			if mode == "concurrent" {
				b, _ := os.ReadFile(file)
				os.WriteFile(file, append(b, []byte("\n[Added Associations]\napplication/pdf=viewer.desktop;\n")...), 0640)
			}
			if mode == "user_changed" {
				os.WriteFile(file, []byte("[Default Applications]\nx-scheme-handler/upwork=other.desktop\n"), 0640)
			}
			if mode == "recovery" {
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
			case "concurrent":
				if !bytes.Contains(after, []byte("viewer.desktop")) || !bytes.Contains(after, []byte("x-scheme-handler/upwork=upwork.desktop;")) {
					t.Fatalf("concurrent edits lost: %s", after)
				}
			case "user_changed":
				if !bytes.Contains(after, []byte("other.desktop")) {
					t.Fatal("overwrote user-selected handler")
				}
			default:
				if !bytes.Equal(after, before) {
					t.Fatalf("original MIME bytes not restored: %q", after)
				}
			}
			if mode == "symlink" {
				s, e := os.Lstat(file)
				if e != nil || s.Mode()&os.ModeSymlink == 0 {
					t.Fatal("config symlink replaced")
				}
			}
			if _, e = os.Stat(filepath.Join(lab, handlerStateName)); !os.IsNotExist(e) {
				t.Fatal("recovery record not cleaned")
			}
			entries, _ := os.ReadDir(filepath.Join(data, "applications"))
			if len(entries) != 0 {
				t.Fatal("desktop entry leaked")
			}
		})
	}
}
