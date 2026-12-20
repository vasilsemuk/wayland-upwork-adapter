package cli

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/godbus/dbus/v5"
	"github.com/spf13/cobra"
)

func newDiagnoseCommand() *cobra.Command {
	return &cobra.Command{Use: "diagnose", Short: "Inspect desktop services and runtime dependencies without capturing a frame", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		out := c.OutOrStdout()
		fmt.Fprintf(out, "session=%s wayland=%s hyprland=%t\n", os.Getenv("XDG_SESSION_TYPE"), os.Getenv("WAYLAND_DISPLAY"), os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "")
		for _, p := range []string{"node", "bwrap", "gst-launch-1.0", "gst-inspect-1.0", "hyprctl", "xdg-mime"} {
			path, err := exec.LookPath(p)
			if err != nil {
				fmt.Fprintf(out, "%s: unavailable\n", p)
			} else {
				fmt.Fprintf(out, "%s: %s\n", p, path)
			}
		}
		for _, plugin := range []string{"pipewiresrc", "videoconvert", "pngenc", "fdsink"} {
			err := exec.CommandContext(c.Context(), "gst-inspect-1.0", plugin).Run()
			fmt.Fprintf(out, "GStreamer %s: available=%t\n", plugin, err == nil)
		}
		bus, err := dbus.ConnectSessionBus()
		if err != nil {
			fmt.Fprintf(out, "session D-Bus: unavailable (%v)\n", err)
		} else {
			defer bus.Close()
			var owned bool
			err = bus.BusObject().CallWithContext(c.Context(), "org.freedesktop.DBus.NameHasOwner", 0, "org.freedesktop.portal.Desktop").Store(&owned)
			if err != nil {
				fmt.Fprintf(out, "desktop portal: %v\n", err)
			} else {
				fmt.Fprintf(out, "desktop portal present: %t (false may mean not yet activated)\n", owned)
			}
		}
		fmt.Fprintln(out, "Integration: unofficial screenshot-only patch for reviewed builds (tools/upwork-lab/profiles.js); use the copy launcher, not system Upwork.")
		fmt.Fprintln(out, "No keyboard/mouse collection in wayup. Work Diary acceptance and payment protection are not certified.")
		return nil
	}}
}
