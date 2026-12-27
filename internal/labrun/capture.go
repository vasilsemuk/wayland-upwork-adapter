package labrun

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/vasilsemuk/wayland-upwork-adapter/internal/frameipc"
)

func verifyCopy(ctx context.Context, o Options) (string, string, string, error) {
	lab, err := filepath.Abs(o.Lab)
	if err != nil {
		return "", "", "", err
	}
	scripts, err := filepath.Abs(o.Tools)
	if err != nil {
		return "", "", "", err
	}
	data, err := os.ReadFile(filepath.Join(lab, "manifest.json"))
	if err != nil {
		return "", "", "", err
	}
	var m struct{ Diagnostic, Connected bool }
	if err = json.Unmarshal(data, &m); err != nil {
		return "", "", "", fmt.Errorf("invalid copy manifest: %w", err)
	}
	if m.Diagnostic || !m.Connected {
		return "", "", "", fmt.Errorf("upwork requires a --connected copy without diagnostic hooks")
	}
	helper := filepath.Join(lab, "helper")
	if s, e := os.Stat(helper); e != nil || !s.Mode().IsRegular() || s.Mode()&0111 == 0 {
		return "", "", "", fmt.Errorf("build copy/helper from ./cmd/ipc-experiment-helper first")
	}
	cmd := exec.CommandContext(ctx, "node", filepath.Join(scripts, "verify.js"), lab)
	cmd.Stdout = o.Out
	cmd.Stderr = o.Err
	if err = cmd.Run(); err != nil {
		return "", "", "", fmt.Errorf("verify copy: %w", err)
	}
	return lab, scripts, helper, nil
}

type captureService struct {
	*child
	unavailable chan struct{}
}

// startCapture returns only after a real validated JPEG is available. The
// returned child owns its process group; callers must stop it on every exit.
func startCapture(ctx context.Context, o Options, log *slog.Logger) (*captureService, string, error) {
	cmd := exec.Command(o.Wayup, "ipc-serve", "--consent-timeout", o.ConsentTimeout.String())
	cmd.Stderr = o.Err
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	process, err := start(cmd)
	if err != nil {
		return nil, "", err
	}
	server := &captureService{child: process, unavailable: make(chan struct{})}
	success := false
	defer func() {
		if !success {
			server.stop()
		}
	}()
	socketReady := make(chan string, 1)
	go func() {
		scan := bufio.NewScanner(stdout)
		if scan.Scan() {
			socketReady <- scan.Text()
		}
		for scan.Scan() {
			if scan.Text() == frameipc.CaptureUnavailable {
				close(server.unavailable)
				return
			}
		}
	}()
	timer := time.NewTimer(o.ConsentTimeout + 5*time.Second)
	defer timer.Stop()
	var socket string
	log.Info("capture starting; select a monitor in the system dialog")
	select {
	case <-ctx.Done():
		return nil, "", ctx.Err()
	case <-server.done:
		return nil, "", fmt.Errorf("capture service exited: %v", server.err)
	case <-timer.C:
		return nil, "", fmt.Errorf("capture service readiness timeout")
	case socket = <-socketReady:
	}
	readyCtx, cancelReady := context.WithTimeout(ctx, 10*time.Second)
	defer cancelReady()
	for {
		response, e := frameipc.Capture(readyCtx, socket, 3*time.Second)
		if e == nil {
			log.Info("capture and IPC ready", "width", response.Snapshot.Width, "height", response.Snapshot.Height, "timestamp_basis", response.TimestampBasis)
			break
		}
		select {
		case <-readyCtx.Done():
			return nil, "", fmt.Errorf("no valid frame: %w", e)
		case <-server.done:
			return nil, "", fmt.Errorf("capture service exited: %v", server.err)
		case <-server.unavailable:
			return nil, "", fmt.Errorf("capture unavailable before readiness; restart and authorize again")
		case <-time.After(100 * time.Millisecond):
		}
	}
	success = true
	return server, socket, nil
}
