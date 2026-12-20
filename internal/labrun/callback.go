package labrun

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type desktopSession struct {
	Socket, Tools, HostBus, RunnerStart string
	Runner                              int
}

func processStart(pid int) string {
	data, e := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if e != nil {
		return ""
	}
	// comm can contain spaces/parentheses; starttime is field 22.
	i := strings.LastIndex(string(data), ") ")
	if i < 0 {
		return ""
	}
	fields := strings.Fields(string(data[i+2:]))
	if len(fields) < 20 {
		return ""
	}
	return fields[19]
}
func publishDesktop(lab, scripts, socket, address string) (func(), error) {
	tmp := filepath.Join(filepath.Dir(socket), "desktop-tmp")
	if e := os.Mkdir(tmp, 0700); e != nil {
		return nil, errors.New("cannot create private desktop runtime")
	}
	keepTmp := false
	defer func() {
		if !keepTmp {
			os.RemoveAll(tmp)
		}
	}()
	state := desktopSession{Socket: socket, Tools: scripts, HostBus: address, Runner: os.Getpid(), RunnerStart: processStart(os.Getpid())}
	filename := filepath.Join(lab, "active-desktop.json")
	f, e := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return nil, errors.New("connected desktop descriptor already exists or is inaccessible; do not run two connected sessions")
	}
	e = json.NewEncoder(f).Encode(state)
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		os.Remove(filename)
		return nil, errors.New("cannot write connected desktop descriptor")
	}
	keepTmp = true
	return func() { os.Remove(filename); os.RemoveAll(tmp) }, nil
}
func readDesktop(lab string) (desktopSession, error) {
	return readDesktopSession(lab, true)
}

func readDesktopSession(lab string, requireUpwork bool) (desktopSession, error) {
	var state desktopSession
	filename := filepath.Join(lab, "active-desktop.json")
	fd, e := syscall.Open(filename, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if e != nil {
		return state, errors.New("no active adapter session; start make adapter first")
	}
	f := os.NewFile(uintptr(fd), filename)
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return state, errors.New("cannot inspect connected desktop descriptor")
	}
	owner, ok := st.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != uint32(os.Getuid()) || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 16384 {
		return state, errors.New("unsafe connected desktop descriptor")
	}
	if json.NewDecoder(io.LimitReader(f, 16385)).Decode(&state) != nil {
		return state, errors.New("invalid connected desktop descriptor")
	}
	if state.RunnerStart == "" || processStart(state.Runner) != state.RunnerStart {
		return state, errors.New("connected desktop is no longer running")
	}
	for _, p := range []string{filepath.Dir(state.Socket), filepath.Join(filepath.Dir(state.Socket), "desktop-tmp")} {
		s, e := os.Lstat(p)
		if e != nil {
			return state, errors.New("connected desktop runtime unavailable")
		}
		owner, ok := s.Sys().(*syscall.Stat_t)
		if !ok || owner.Uid != uint32(os.Getuid()) || !s.IsDir() || s.Mode().Perm()&0077 != 0 {
			return state, errors.New("unsafe connected desktop runtime")
		}
	}
	s, e := os.Lstat(state.Socket)
	if e != nil || s.Mode()&os.ModeSocket == 0 {
		return state, errors.New("connected IPC is no longer available")
	}
	if requireUpwork {
		// Do not start a new primary application for a stale callback. The pinned
		// build uses this native Electron singleton socket in its private profile.
		link, e := os.Readlink(filepath.Join(lab, "profile", ".Upwork", "Upwork", "UserData", "SingletonSocket"))
		if e != nil || !strings.HasPrefix(link, "/tmp/") || filepath.Clean(link) != link {
			return state, errors.New("active Upwork singleton socket unavailable")
		}
		native := filepath.Join(filepath.Dir(state.Socket), "desktop-tmp", strings.TrimPrefix(link, "/tmp/"))
		singleton, e := os.Lstat(native)
		if e != nil || singleton.Mode()&os.ModeSocket == 0 {
			return state, errors.New("active Upwork singleton socket is closed")
		}
	}
	if !filepath.IsAbs(state.Tools) || !filepath.IsAbs(state.Socket) || state.HostBus == "" {
		return state, errors.New("invalid connected desktop paths")
	}
	return state, nil
}
func validateCallback(uri string) error {
	u, e := url.Parse(uri)
	if len(uri) > 65536 || e != nil || u.User != nil || !strings.EqualFold(u.Scheme, "upwork") || !strings.EqualFold(u.Host, "www.upwork.com") {
		return errors.New("expected an Upwork browser-return link")
	}
	return nil
}

// recordBrowserReturn stores controlled metadata only, never the URI or tokens.
func recordBrowserReturn(lab, stage string) {
	data, _ := json.Marshal(struct {
		At    time.Time `json:"at"`
		Stage string    `json:"stage"`
	}{time.Now().UTC(), stage})
	f, e := os.CreateTemp(lab, ".wayup-browser-return-*")
	if e != nil {
		return
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, e = f.Write(data); e != nil {
		f.Close()
		return
	}
	if f.Close() != nil {
		return
	}
	_ = os.Rename(tmp, filepath.Join(lab, "browser-return-status.json"))
}

// ReturnToUpwork forwards the opaque URL via Upwork's own second-instance
// mechanism in the same private profile/tmp. It does not interpret credentials,
// change OAuth checks, register a system protocol handler or start a tracker.
func ReturnToUpwork(ctx context.Context, lab, uri string) error {
	if e := validateCallback(uri); e != nil {
		return e
	}
	lab, e := filepath.Abs(lab)
	if e != nil {
		return errors.New("invalid connected copy path")
	}
	state, e := readDesktop(lab)
	if e != nil {
		recordBrowserReturn(lab, "inactive-or-unsafe-session")
		return e
	}
	recordBrowserReturn(lab, "dispatching-to-native-process")
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(state.Tools, "run-connected.sh"), lab, filepath.Join(lab, "helper"), state.Socket, "--callback", uri)
	cmd.Env = append(connectedEnvironment(os.Environ()), "WAYUP_HOST_BUS_ADDRESS="+state.HostBus)
	// The application may print the auth URL on second-instance handling. Discard
	// secondary-process output, and never include argv in returned errors.
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if cmd.Run() != nil {
		recordBrowserReturn(lab, "native-command-failed")
		return errors.New("cannot deliver browser return to the active Upwork copy")
	}
	recordBrowserReturn(lab, "native-command-exited")
	return nil
}
