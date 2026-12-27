package desktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const upworkMIME = "x-scheme-handler/upwork"
const handlerStateName = "login-handler.json"

type handlerState struct {
	DesktopPath, DesktopID, MimePath string
	Before, Installed                []byte
	Existed                          bool
	Mode                             uint32
}

func mimeCommand(ctx context.Context, args ...string) (string, error) {
	out, e := exec.CommandContext(ctx, "xdg-mime", args...).Output()
	if e != nil {
		return "", errors.New("xdg-mime request failed")
	}
	return strings.TrimSpace(string(out)), nil
}
func desktopArg(arg string) (string, error) {
	if !filepath.IsAbs(arg) || strings.ContainsAny(arg, "\x00\r\n\"`$\\%") {
		return "", errors.New("unsupported path characters for desktop handler")
	}
	return "\"" + arg + "\"", nil
}
func saveHandlerState(lab string, s handlerState, exclusive bool) error {
	data, e := json.Marshal(s)
	if e != nil {
		return e
	}
	if !exclusive {
		f, e := os.CreateTemp(lab, ".wayup-handler-*")
		if e != nil {
			return e
		}
		name := f.Name()
		defer os.Remove(name)
		_, e = f.Write(data)
		if e == nil {
			e = f.Sync()
		}
		closeErr := f.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
		return os.Rename(name, filepath.Join(lab, handlerStateName))
	}
	f, e := os.OpenFile(filepath.Join(lab, handlerStateName), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return errors.New("login handler recovery file already exists or is inaccessible; run restore-login-handler first")
	}
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		os.Remove(filepath.Join(lab, handlerStateName))
		if e != nil {
			return e
		}
		return closeErr
	}
	return nil
}
func defaultValue(data []byte) (string, bool) {
	section := false
	for _, line := range strings.Split(string(data), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "[") {
			section = trim == "[Default Applications]"
			continue
		}
		if section && strings.HasPrefix(trim, upworkMIME+"=") {
			return strings.TrimPrefix(trim, upworkMIME+"="), true
		}
	}
	return "", false
}
func defaultIDs(value string) []string {
	var ids []string
	for _, id := range strings.Split(value, ";") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}
func hasDefault(value, id string) bool {
	for _, item := range defaultIDs(value) {
		if item == id {
			return true
		}
	}
	return false
}
func restoreOwnedDefault(current, before []byte, id string) []byte {
	value, _ := defaultValue(before)
	section := false
	lines := strings.Split(string(current), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "[") {
			section = trim == "[Default Applications]"
		}
		if section && strings.HasPrefix(trim, upworkMIME+"=") && hasDefault(strings.TrimPrefix(trim, upworkMIME+"="), id) {
			ids := defaultIDs(strings.TrimPrefix(trim, upworkMIME+"="))
			// Restore the prior default only if ours is still primary. A user's
			// newly selected primary takes precedence. Retain added fallbacks.
			if ids[0] == id {
				ids = append(defaultIDs(value), ids...)
			}
			seen := make(map[string]bool)
			var restored []string
			for _, item := range ids {
				if item != id && !seen[item] {
					seen[item] = true
					restored = append(restored, item)
				}
			}
			if len(restored) > 0 {
				out = append(out, upworkMIME+"="+strings.Join(restored, ";")+";")
			}
			continue
		}
		out = append(out, line)
	}
	return []byte(strings.Join(out, "\n"))
}
func writeConfig(path string, data []byte, mode os.FileMode) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".wayup-mime-*")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if e = f.Chmod(mode); e == nil {
		_, e = f.Write(data)
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, path)
}

// Let xdg-utils format its update in a private directory. Some versions replace
// mimeapps.list with rename instead of following its symlink. They must never
// get to replace the user's actual directory entry.
func prepareDefault(ctx context.Context, lab string, state handlerState) ([]byte, error) {
	dir, err := os.MkdirTemp(lab, ".wayup-mime-update-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "mimeapps.list")
	if state.Existed {
		if err = os.WriteFile(file, state.Before, 0600); err != nil {
			return nil, err
		}
	}
	cmd := exec.CommandContext(ctx, "xdg-mime", "default", state.DesktopID, upworkMIME)
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+dir)
	if err = cmd.Run(); err != nil {
		return nil, errors.New("prepare temporary login MIME default failed")
	}
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, errors.New("unsupported temporary MIME configuration")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	value, selected := defaultValue(data)
	if !selected || strings.TrimSuffix(value, ";") != state.DesktopID {
		return nil, errors.New("xdg-mime did not prepare the requested login default")
	}
	return data, nil
}

func installDefault(state handlerState) error {
	// Do not discard edits made while xdg-utils was preparing the update. The
	// stored path is the original resolved target, so writeConfig preserves the
	// user's mimeapps.list symlink and its exact original link text.
	info, err := os.Lstat(state.MimePath)
	if state.Existed {
		if err != nil || !info.Mode().IsRegular() || uint32(info.Mode().Perm()) != state.Mode {
			return errors.New("MIME configuration changed before login registration; retry after resolving concurrent edits")
		}
		current, err := os.ReadFile(state.MimePath)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, state.Before) {
			return errors.New("MIME configuration changed before login registration; retry after resolving concurrent edits")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return errors.New("MIME configuration appeared before login registration; retry after resolving concurrent edits")
	}
	return writeConfig(state.MimePath, state.Installed, os.FileMode(state.Mode))
}

// InstallLoginHandler is explicitly opt-in. It temporarily changes only the
// user's upwork:// default, retaining a recovery record before the change.
func InstallLoginHandler(ctx context.Context, lab, executable string) (func() error, error) {
	if os.Getenv("KDE_SESSION_VERSION") != "" || strings.Contains(strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")), "lxqt") {
		return nil, errors.New("temporary handler requires the generic xdg-mime backend; KDE/LXQt is unsupported")
	}
	executable, e := desktopArg(executable)
	if e != nil {
		return nil, e
	}
	copyArg, e := desktopArg(lab)
	if e != nil {
		return nil, e
	}
	config, e := os.UserConfigDir()
	if e != nil {
		return nil, e
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, e := os.UserHomeDir()
		if e != nil {
			return nil, e
		}
		data = filepath.Join(home, ".local", "share")
	}
	if !filepath.IsAbs(config) || !filepath.IsAbs(data) {
		return nil, errors.New("XDG desktop directories must be absolute")
	}
	if e = os.MkdirAll(config, 0700); e != nil {
		return nil, e
	}
	apps := filepath.Join(data, "applications")
	if e = os.MkdirAll(apps, 0700); e != nil {
		return nil, e
	}
	sum := sha256.Sum256([]byte(lab))
	id := "wayup-upwork-login-" + hex.EncodeToString(sum[:6]) + ".desktop"
	state := handlerState{DesktopPath: filepath.Join(apps, id), DesktopID: id, MimePath: filepath.Join(config, "mimeapps.list"), Mode: 0600}
	info, e := os.Lstat(state.MimePath)
	if e == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			state.MimePath, e = filepath.EvalSymlinks(state.MimePath)
			if e != nil {
				return nil, e
			}
			info, e = os.Stat(state.MimePath)
			if e != nil {
				return nil, e
			}
		}
		if !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return nil, errors.New("unsupported MIME configuration file")
		}
		state.Existed = true
		state.Mode = uint32(info.Mode().Perm())
		state.Before, e = os.ReadFile(state.MimePath)
		if e != nil {
			return nil, e
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return nil, e
	}
	if _, e = mimeCommand(ctx, "query", "default", upworkMIME); e != nil {
		return nil, e
	}
	if e = saveHandlerState(lab, state, true); e != nil {
		return nil, e
	}
	// env provides a simple first Exec word for xdg-utils, whose lookup cannot
	// parse a quoted executable path (even though desktop launchers support it).
	desktop := "[Desktop Entry]\nType=Application\nName=Upwork via wayup (active copy)\nNoDisplay=true\nTerminal=false\nExec=/usr/bin/env " + executable + " upwork-callback " + copyArg + " %u\nMimeType=" + upworkMIME + ";\n"
	f, e := os.OpenFile(state.DesktopPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if e != nil {
		os.Remove(filepath.Join(lab, handlerStateName))
		return nil, errors.New("login desktop entry already exists or cannot be created")
	}
	_, e = f.WriteString(desktop)
	closeErr := f.Close()
	rollback := func(cause error) (func() error, error) {
		if e := RestoreLoginHandler(lab); e != nil {
			return nil, fmt.Errorf("%w; handler rollback failed; run restore-login-handler: %v", cause, e)
		}
		return nil, cause
	}
	if e != nil || closeErr != nil {
		return rollback(errors.New("cannot write login desktop entry"))
	}
	state.Installed, e = prepareDefault(ctx, lab, state)
	if e != nil {
		return rollback(e)
	}
	// Persist both snapshots before changing the real file, including for
	// recovery after a crash between installation and the verification query.
	if e = saveHandlerState(lab, state, false); e != nil {
		return rollback(e)
	}
	if e = installDefault(state); e != nil {
		return rollback(e)
	}
	actual, e := mimeCommand(ctx, "query", "default", upworkMIME)
	if e != nil || actual != id {
		return rollback(errors.New("desktop-specific MIME configuration overrides login handler"))
	}
	return func() error { return RestoreLoginHandler(lab) }, nil
}

// RestoreLoginHandler restores exact original bytes if the file is unchanged;
// otherwise it removes only our mapping and preserves concurrent user edits.
func RestoreLoginHandler(lab string) error {
	name := filepath.Join(lab, handlerStateName)
	fd, e := syscall.Open(name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if e != nil {
		return errors.New("login handler recovery record unavailable")
	}
	f := os.NewFile(uintptr(fd), name)
	info, e := f.Stat()
	if e != nil {
		f.Close()
		return e
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != uint32(os.Getuid()) || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 4<<20 {
		f.Close()
		return errors.New("unsafe login handler recovery record")
	}
	var s handlerState
	e = json.NewDecoder(f).Decode(&s)
	f.Close()
	if e != nil {
		return errors.New("invalid login handler recovery record")
	}
	if !filepath.IsAbs(s.MimePath) || !filepath.IsAbs(s.DesktopPath) || filepath.Base(s.DesktopPath) != s.DesktopID || !strings.HasPrefix(s.DesktopID, "wayup-upwork-login-") {
		return errors.New("invalid handler recovery paths")
	}
	current, e := os.ReadFile(s.MimePath)
	if e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	value, selected := defaultValue(current)
	if selected && hasDefault(value, s.DesktopID) {
		if len(s.Installed) > 0 && bytes.Equal(current, s.Installed) {
			if s.Existed {
				e = writeConfig(s.MimePath, s.Before, os.FileMode(s.Mode))
			} else {
				e = os.Remove(s.MimePath)
			}
		} else {
			info, statErr := os.Stat(s.MimePath)
			if statErr != nil {
				return statErr
			}
			e = writeConfig(s.MimePath, restoreOwnedDefault(current, s.Before, s.DesktopID), info.Mode().Perm())
		}
		if e != nil {
			return fmt.Errorf("restore login MIME configuration: %w", e)
		}
	}
	if e = os.Remove(s.DesktopPath); e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	return os.Remove(name)
}
