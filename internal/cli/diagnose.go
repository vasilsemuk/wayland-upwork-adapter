package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/spf13/cobra"
)

type checkReport struct {
	out              io.Writer
	failed, warnings int
	copyReady        bool
	sessionRecord    bool
}

func (r *checkReport) add(status, name, detail string) {
	if status == "FAIL" {
		r.failed++
	}
	if status == "WARN" {
		r.warnings++
	}
	fmt.Fprintf(r.out, "[%s] %s: %s\n", status, name, detail)
}
func (r *checkReport) require(ok bool, name, detail, hint string) {
	if ok {
		r.add("PASS", name, detail)
	} else {
		r.add("FAIL", name, hint)
	}
}

func checkCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	call, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	output, err := exec.CommandContext(call, name, args...).Output()
	if call.Err() != nil {
		return nil, call.Err()
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			detail := strings.TrimSpace(string(exit.Stderr))
			detail, _, _ = strings.Cut(detail, "\n")
			if len(detail) > 500 {
				detail = detail[:500]
			}
			return nil, fmt.Errorf("%s", detail)
		}
	}
	return output, err
}

func socketExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode()&os.ModeSocket != 0
}

func checkDesktopPortal(ctx context.Context, r *checkReport) {
	call, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	bus, err := dbus.ConnectSessionBus(dbus.WithContext(call))
	if err != nil {
		r.add("FAIL", "Desktop portal", "session D-Bus unavailable; run from your logged-in graphical session")
		return
	}
	defer bus.Close()
	object := bus.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	var sources dbus.Variant
	err = object.CallWithContext(call, "org.freedesktop.DBus.Properties.Get", 0, "org.freedesktop.portal.ScreenCast", "AvailableSourceTypes").Store(&sources)
	if err != nil {
		r.add("FAIL", "ScreenCast portal", "monitor sharing unavailable; check xdg-desktop-portal and its Hyprland backend")
		return
	}
	types, ok := sources.Value().(uint32)
	r.require(ok && types&1 != 0, "ScreenCast portal", "monitor capture advertised (permission not requested)", "backend does not advertise monitor capture")
	var cursor dbus.Variant
	err = object.CallWithContext(call, "org.freedesktop.DBus.Properties.Get", 0, "org.freedesktop.portal.ScreenCast", "AvailableCursorModes").Store(&cursor)
	if err == nil {
		modes, ok := cursor.Value().(uint32)
		r.require(ok && modes&1 != 0, "Portal cursor mode", "hidden cursor supported", "backend does not advertise the hidden-cursor mode used by this adapter")
	} else {
		r.add("WARN", "Portal cursor mode", "capability could not be read; actual capture still needs testing")
	}
	var version dbus.Variant
	if err = object.CallWithContext(call, "org.freedesktop.DBus.Properties.Get", 0, "org.freedesktop.portal.OpenURI", "version").Store(&version); err != nil {
		r.add("WARN", "Browser portal", "OpenURI unavailable; browser login may fail")
	} else {
		r.add("PASS", "Browser portal", "OpenURI interface available")
	}
}

const inspectBuild = `
const fs=require('fs'),path=require('path');
try {
 const tools=path.resolve(process.argv[1]),source=process.argv[2];
 const api=require(path.join(tools,'prepare.js'));
 const p=api.profileForArchive(fs.readFileSync(path.join(source,'resources','app.asar')));
 api.checkBinaries(source,p);
 console.log(JSON.stringify({version:p.version,electron:p.electron,validation:p.validation}));
} catch(e) { console.error(e.message); process.exitCode=1; }
`

func checkUpwork(ctx context.Context, r *checkReport, tools, copyDir string) {
	output, err := checkCommand(ctx, "node", "-e", inspectBuild, "--", tools, "/opt/Upwork")
	if err != nil {
		r.add("FAIL", "Upwork build", err.Error()+"; use a reviewed official build in /opt/Upwork")
		return
	}
	var build struct{ Version, Electron, Validation string }
	if err = json.Unmarshal(output, &build); err != nil || build.Version == "" || build.Electron == "" {
		r.add("FAIL", "Upwork build", "could not read verified build metadata; check the installed adapter scripts")
		return
	}
	r.add("PASS", "Upwork build", build.Version+" / Electron "+build.Electron+"; archive, executable, native module and sandbox checked")
	if strings.Contains(build.Validation, "offline") {
		r.add("WARN", "Build evidence", build.Validation)
	}
	if _, err = os.Stat(copyDir); os.IsNotExist(err) {
		r.add("WARN", "Upwork copy", "not prepared; checkout: make prepare-upwork; installed: wayup-upwork --adapter")
		return
	} else if err != nil {
		r.add("FAIL", "Upwork copy", err.Error())
		return
	}
	output, err = checkCommand(ctx, "node", filepath.Join(tools, "verify.js"), copyDir)
	if err != nil {
		r.add("FAIL", "Upwork copy", err.Error()+"; preserve the profile and prepare a separate matching copy")
		return
	}
	r.add("PASS", "Upwork copy", strings.TrimSpace(string(output)))
	r.copyReady = true
	for _, name := range []string{"wayup", "helper"} {
		info, err := os.Stat(filepath.Join(copyDir, name))
		r.require(err == nil && info.Mode().IsRegular() && info.Mode()&0111 != 0, "Copy "+name, "executable present", "missing executable; run make prepare-upwork or the installed launcher")
	}
	if _, err := os.Lstat(filepath.Join(copyDir, "active-desktop.json")); err == nil {
		r.sessionRecord = true
		r.add("WARN", "Adapter session", "a session record exists; launch Upwork if its adapter is waiting, otherwise inspect/quit/recover that session before starting again")
	}
}

func runCompatibilityCheck(ctx context.Context, out io.Writer, tools, copyDir string) error {
	r := &checkReport{out: out}
	fmt.Fprintln(out, "Wayup compatibility check — no screenshots, login or tracking will be started.")
	fmt.Fprintf(out, "Copy: %s\n", copyDir)
	r.require(os.Geteuid() != 0, "User", "running without root privileges", "run wayup as your desktop user, without sudo")
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	info, err := os.Lstat(runtime)
	private := false
	if err == nil {
		owner, ok := info.Sys().(*syscall.Stat_t)
		private = ok && filepath.IsAbs(runtime) && info.IsDir() && owner.Uid == uint32(os.Geteuid()) && info.Mode().Perm()&0077 == 0
	}
	r.require(private, "Runtime directory", runtime, "XDG_RUNTIME_DIR must be an absolute, private, user-owned directory")
	display := os.Getenv("WAYLAND_DISPLAY")
	path := display
	if !filepath.IsAbs(path) {
		path = filepath.Join(runtime, path)
	}
	r.require(os.Getenv("XDG_SESSION_TYPE") == "wayland" && display != "" && socketExists(path), "Wayland session", display, "run from a Wayland session with an accessible WAYLAND_DISPLAY socket")
	signature := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	valid := signature != "" && filepath.Base(signature) == signature && signature != "." && signature != ".."
	r.require(valid && socketExists(filepath.Join(runtime, "hypr", signature, ".socket2.sock")), "Hyprland IPC", "event socket available", "Hyprland instance/event socket missing; run inside Hyprland")
	r.require(socketExists(filepath.Join(runtime, "pipewire-0")), "PipeWire", "default socket available", "PipeWire socket missing; check your user pipewire service")
	for _, program := range []string{"node", "bwrap", "gst-launch-1.0", "gst-inspect-1.0", "hyprctl", "xdg-mime"} {
		path, err := exec.LookPath(program)
		r.require(err == nil, program, path, "missing executable; install its Arch runtime dependency")
	}
	for _, plugin := range []string{"pipewiresrc", "videoconvert", "pngenc", "fdsink"} {
		_, err := checkCommand(ctx, "gst-inspect-1.0", plugin)
		r.require(err == nil, "GStreamer "+plugin, "available", "plugin unavailable; check gst-plugin-pipewire, gst-plugins-good and gst-plugins-base-libs")
	}
	if _, err := checkCommand(ctx, "systemctl", "--user", "is-active", "wireplumber.service"); err != nil {
		r.add("WARN", "WirePlumber", "user service is not active or not inspectable; verify your PipeWire session manager")
	} else {
		r.add("PASS", "WirePlumber", "user service active")
	}
	checkDesktopPortal(ctx, r)
	checkUpwork(ctx, r, tools, copyDir)
	r.add("WARN", "Runtime validation", "screen permission, actual frame contents and Work Diary are not tested by this command")
	fmt.Fprintf(out, "\nResult: %d blocking issue(s), %d warning(s).\n", r.failed, r.warnings)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if r.failed > 0 {
		fmt.Fprintln(out, "Next: fix the FAIL items and run wayup check again. Do not start tracking to test this.")
		return fmt.Errorf("compatibility check found %d blocking issue(s)", r.failed)
	}
	if r.sessionRecord {
		fmt.Fprintln(out, "Next: if the existing adapter is waiting, use wayup upwork launch. Otherwise inspect its session record before starting another adapter.")
		return nil
	}
	if !r.copyReady {
		fmt.Fprintln(out, "Prepare first: make prepare-upwork (checkout), or wayup-upwork --adapter (installed).")
	}
	fmt.Fprintln(out, "Next: wayup adapter start, approve a monitor, then wayup upwork launch in another terminal.\nUse the same COPY path in both commands if you selected a custom directory.\nExit status 0 means no blocking preflight issues; it does not certify end-to-end tracking.")
	return nil
}

func newCheckCommand(cfg *config) *cobra.Command {
	var tools, copyDir string
	cmd := &cobra.Command{Use: "check", Short: "Check environment and Upwork compatibility without capturing a screen", Args: cobra.NoArgs, Annotations: map[string]string{"config": "true"}, RunE: func(c *cobra.Command, _ []string) error {
		if !c.Flags().Changed("tools-dir") {
			tools = cfg.ToolsDir
		}
		if !c.Flags().Changed("copy") {
			copyDir = cfg.CopyDir
		}
		tools, err := filepath.Abs(tools)
		if err != nil {
			return err
		}
		copyDir, err = filepath.Abs(copyDir)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
		defer cancel()
		return runCompatibilityCheck(ctx, c.OutOrStdout(), tools, copyDir)
	}}
	cmd.Flags().StringVar(&copyDir, "copy", "", "prepared copy to verify (defaults to configured copy_dir)")
	cmd.Flags().StringVar(&tools, "tools-dir", "", "adapter scripts directory (normally detected automatically)")
	return cmd
}
