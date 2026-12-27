package labrun

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/vasilsemuk/wayland-upwork-adapter/internal/desktop"
	"github.com/vasilsemuk/wayland-upwork-adapter/internal/frameipc"
)

func connectedEnvironment(env []string) []string {
	clean := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "WAYUP_LAB_DIAGNOSTIC") {
			continue
		}
		clean = append(clean, entry)
	}
	return clean
}

// RunConnected starts the normal patched copy with network access and a
// separate real profile. Only Upwork's own caller requests screenshots. There
// is no diagnostic hook, mock input, automatic timer, or automatic login.
func RunConnected(ctx context.Context, o Options) error {
	return runConnected(ctx, o, func() error { return ensureNoOtherUpwork("/proc") })
}

func runConnected(ctx context.Context, o Options, checkInstances func() error) error {
	if o.ConsentTimeout <= 0 {
		return fmt.Errorf("consent timeout must be positive")
	}
	if o.LoginHandler || o.WaitForLaunch {
		if err := checkInstances(); err != nil {
			return err
		}
	}
	lab, scripts, helper, err := verifyCopy(ctx, o)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(lab, "active-desktop.json")); err == nil {
		return fmt.Errorf("adapter session record already exists; use launch for its waiting session, or quit/recover it before preparing again")
	} else if !os.IsNotExist(err) {
		return err
	}
	log := slog.New(slog.NewTextHandler(o.Err, nil))
	log.Warn("experimental screenshot integration; Work Diary and real activity remain unverified")
	server, socket, err := startCapture(ctx, o, log)
	if err != nil {
		return err
	}
	defer server.stop()
	hostBus := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if hostBus == "" {
		hostBus = "unix:path=" + filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "bus")
	}
	cleanupDesktop, err := publishDesktop(lab, scripts, socket, hostBus)
	if err != nil {
		return err
	}
	defer cleanupDesktop()
	if o.LoginHandler {
		restore, err := desktop.InstallLoginHandler(ctx, lab, filepath.Join(lab, "wayup"))
		if err != nil {
			return err
		}
		defer func() {
			if err := restore(); err != nil {
				log.Error("login handler restoration failed; run wayup restore-login-handler", "copy", lab, "error", err)
			}
		}()
		log.Info("temporary upwork:// handler selected; previous user setting will be restored on exit")
	} else {
		log.Warn("browser return uses existing OS handler; choose return-to-upwork manually or use make upwork-login")
	}
	launchStarted := false
	var launchClient *net.UnixConn
	if o.WaitForLaunch {
		gate, err := openLaunchGate(socket)
		if err != nil {
			return fmt.Errorf("create launch socket: %w", err)
		}
		defer gate.Close()
		waitCtx, cancelWait := context.WithCancel(ctx)
		go func() {
			select {
			case <-server.done:
				cancelWait()
			case <-server.unavailable:
				cancelWait()
			case <-waitCtx.Done():
			}
		}()
		log.Info("adapter ready; waiting for Upwork launch", "copy", lab)
		launchClient, err = gate.Wait(waitCtx)
		cancelWait()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("capture unavailable before launch; restart and authorize again: %w", err)
		}
		defer launchClient.Close()
		// Tell the requester about every failure before an application is started.
		defer func() {
			if !launchStarted {
				_, _ = io.WriteString(launchClient, "ERROR launch failed; see adapter terminal\n")
			}
		}()
		// A system application or update may have appeared while we were waiting.
		if err = checkInstances(); err != nil {
			return err
		}
		if _, _, _, err = verifyCopy(ctx, o); err != nil {
			return err
		}
		captureCtx, cancelCapture := context.WithTimeout(ctx, 5*time.Second)
		_, err = frameipc.Capture(captureCtx, socket, 3*time.Second)
		cancelCapture()
		if err != nil {
			return fmt.Errorf("capture is no longer ready; restart the adapter and authorize again: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-server.unavailable:
		return fmt.Errorf("capture unavailable before launch; restart and authorize again")
	case <-server.done:
		return fmt.Errorf("capture service exited before launch: %v", server.err)
	default:
	}
	cmd := exec.Command(filepath.Join(scripts, "run-connected.sh"), lab, helper, socket)
	cmd.Env = append(connectedEnvironment(os.Environ()), "WAYUP_HOST_BUS_ADDRESS="+hostBus)
	cmd.Stdout = o.Out
	cmd.Stderr = o.Err
	app, err := start(cmd)
	if err != nil {
		return err
	}
	defer app.stop()
	if launchClient != nil {
		launchStarted = true
		if _, err := io.WriteString(launchClient, "OK\n"); err != nil {
			log.Warn("application started but launch acknowledgement was not delivered")
		}
		launchClient.Close()
	}

	log.Info("Upwork copy running with network access and separate profile; no timer started by wayup", "profile", filepath.Join(lab, "profile"))
	serviceDone, unavailable := server.done, server.unavailable
	var captureFailure error
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-unavailable:
			unavailable = nil
			captureFailure = fmt.Errorf("screen capture authorization or layout was lost")
		case <-serviceDone:
			serviceDone = nil
			captureFailure = fmt.Errorf("capture service exited: %v", server.err)
		case <-app.done:
			if app.err != nil {
				return fmt.Errorf("Upwork copy exited: %w", app.err)
			}
			log.Info("Upwork exited; stopping capture and child processes")
			return captureFailure
		}
		// Keep the app/profile alive for a safe stop and synchronization. Never
		// operate the tracker or terminate it just because screen access was lost.
		log.Error("capture unavailable: stop tracking in Upwork, let it sync, then quit and restart the adapter to authorize again; Upwork was not closed automatically", "error", captureFailure)
	}
}
