package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync/atomic"
	"time"

	"github.com/spf13/cobra"
	"github.com/vasilsemuk/wayland-upwork-adapter/internal/frameipc"
	"github.com/vasilsemuk/wayland-upwork-adapter/internal/hyprland"
	"github.com/vasilsemuk/wayland-upwork-adapter/internal/portal"
)

func newFrameServerCommand() *cobra.Command {
	var maxAge, consentTimeout time.Duration
	// Accepted for existing launch scripts; on-demand is now the only mode.
	var onDemand bool
	cmd := &cobra.Command{Use: "ipc-serve", Hidden: true, Short: "Serve frames under one explicit Portal permission lease", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		if !onDemand {
			return fmt.Errorf("only on-demand capture is supported")
		}
		if consentTimeout <= 0 {
			return fmt.Errorf("--consent-timeout must be positive")
		}
		if maxAge <= 0 || maxAge > 2*time.Minute {
			return fmt.Errorf("--max-age must be in (0, 2m]")
		}
		logger := slog.New(slog.NewTextHandler(c.ErrOrStderr(), nil))
		status := func(s string) { logger.Info("capture state", "detail", s) }
		streamCtx, cancelStream := context.WithCancel(c.Context())
		defer cancelStream()
		var timedOut atomic.Bool
		timer := time.AfterFunc(consentTimeout, func() { timedOut.Store(true); cancelStream() })
		session, err := portal.OpenScreenCast(streamCtx, portal.ScreenCastOptions{Status: status})
		timer.Stop()
		if err != nil {
			if timedOut.Load() {
				return fmt.Errorf("screen-sharing consent timed out: %w", err)
			}
			return fmt.Errorf("screen-sharing initialization failed: %w", err)
		}
		defer session.Close()
		if timedOut.Load() {
			return fmt.Errorf("screen-sharing consent timed out")
		}
		if os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") != "" {
			go func() {
				err := hyprland.WatchCaptureLayout(streamCtx)
				if streamCtx.Err() == nil {
					session.Invalidate(err)
					status(err.Error())
				}
			}()
		} else {
			status("Hyprland layout monitoring unavailable; monitor changes are not guarded")
		}
		return serveFrameSession(c.Context(), session, maxAge, c.OutOrStdout(), logger)
	}}
	cmd.Flags().DurationVar(&consentTimeout, "consent-timeout", 2*time.Minute, "time allowed for portal selection and consent")
	cmd.Flags().BoolVar(&onDemand, "on-demand", true, "use a new PipeWire capture per request")
	_ = cmd.Flags().MarkHidden("on-demand")
	cmd.Flags().DurationVar(&maxAge, "max-age", 90*time.Second, "maximum request-to-delivery age (at most 2m)")
	return cmd
}

type frameSession interface {
	frameipc.SessionCapture
	Done() <-chan struct{}
	Err() error
	Close()
}

func serveFrameSession(ctx context.Context, session frameSession, maxAge time.Duration, out io.Writer, logger *slog.Logger) error {
	server, err := frameipc.Listen(os.Getenv("XDG_RUNTIME_DIR"), frameipc.SessionSource{Session: session}, maxAge)
	if err != nil {
		return err
	}
	defer server.Close()
	server.Logger = logger
	logger.Info("IPC ready; one Portal session; new PipeWire frame per request; no cached fallback")
	if _, err := fmt.Fprintln(out, server.Path()); err != nil {
		return err
	}
	watchCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		select {
		case <-session.Done():
			if watchCtx.Err() == nil {
				logger.Error("capture unavailable; restart the adapter to authorize again", "error", session.Err())
				fmt.Fprintln(out, frameipc.CaptureUnavailable)
				// Close a layout-invalidated lease too. Keep IPC alive only to return
				// explicit errors to the application, never cached images.
				session.Close()
			}
		case <-watchCtx.Done():
		}
	}()
	err = server.Serve(ctx)
	cancel()
	<-finished
	return err
}

func newFrameTestCommand() *cobra.Command {
	var maxAge, timeout time.Duration
	cmd := &cobra.Command{Use: "ipc-test SOCKET", Short: "Validate one real JPEG locally without saving it or sending it to Upwork", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, args []string) error {
		if timeout <= 0 {
			return fmt.Errorf("--timeout must be positive")
		}
		ctx, cancel := context.WithTimeout(c.Context(), timeout)
		defer cancel()
		response, err := frameipc.Capture(ctx, args[0], maxAge)
		if err != nil {
			return err
		}
		s := response.Snapshot
		fmt.Fprintf(c.OutOrStdout(), "local IPC result: jpeg=%dx%d bytes=%d capture_started=%s capture_finished=%s monitor=%s; image not saved\n", s.Width, s.Height, len(s.Blob), response.Started.Format(time.RFC3339Nano), response.Finished.Format(time.RFC3339Nano), response.Monitor)
		return nil
	}}
	cmd.Flags().DurationVar(&maxAge, "max-age", 3*time.Second, "maximum capture operation age (not original buffer age)")
	cmd.Flags().DurationVar(&timeout, "timeout", 5*time.Second, "total request timeout")
	return cmd
}
