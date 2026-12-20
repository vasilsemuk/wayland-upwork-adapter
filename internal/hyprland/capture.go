package hyprland

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
)

// WatchCaptureLayout waits for a layout-affecting event. It reads no window
// titles or input events. A config reload conservatively invalidates capture.
func WatchCaptureLayout(ctx context.Context) error {
	path, err := hyprSocket(".socket2.sock")
	if err != nil {
		return err
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	scan := bufio.NewScanner(conn)
	for scan.Scan() {
		event, _, _ := strings.Cut(scan.Text(), ">>")
		switch event {
		case "monitoradded", "monitoraddedv2", "monitorremoved", "configreloaded":
			return fmt.Errorf("capture layout invalidated by Hyprland event %s; restart and authorize again", event)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if scan.Err() != nil {
		return scan.Err()
	}
	return fmt.Errorf("Hyprland event socket closed; capture layout can no longer be verified")
}
