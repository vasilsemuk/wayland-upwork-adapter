package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"github.com/vasilsemuk/wayland-upwork-adapter/internal/labrun"
)

func newConnectedCommand(cfg *config, waitForLaunch, loginDefault bool) *cobra.Command {
	var tools string
	var consent time.Duration
	var loginHandler bool
	use, short := "upwork COPY", "Launch the experimental screenshot-enabled Upwork copy with network access"
	if waitForLaunch {
		use, short = "adapter COPY", "Authorize capture and wait for an explicit Upwork launch request"
	}
	cmd := &cobra.Command{Use: use, Short: short, Args: cobra.MaximumNArgs(1), Annotations: map[string]string{"config": "true"}, RunE: func(c *cobra.Command, args []string) error {
		if !c.Flags().Changed("tools-dir") {
			tools = cfg.ToolsDir
		}
		if !c.Flags().Changed("consent-timeout") {
			var err error
			consent, err = time.ParseDuration(cfg.ConsentTimeout)
			if err != nil {
				return fmt.Errorf("config consent_timeout: %w", err)
			}
		}
		if consent <= 0 {
			return fmt.Errorf("consent timeout must be positive")
		}
		if _, err := os.Stat(filepath.Join(copyArgument(args, cfg), "manifest.json")); os.IsNotExist(err) {
			return fmt.Errorf("Upwork copy is not prepared; run make prepare-upwork from the checkout, or use wayup-upwork --adapter after installation; pass COPY if it is stored elsewhere")
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return labrun.RunConnected(c.Context(), labrun.Options{Lab: copyArgument(args, cfg), Tools: tools, Wayup: exe, ConsentTimeout: consent, LoginHandler: loginHandler, WaitForLaunch: waitForLaunch, Out: c.OutOrStdout(), Err: c.ErrOrStderr()})
	}}
	cmd.Flags().BoolVar(&loginHandler, "login-handler", loginDefault, "temporarily select the user upwork:// handler for this copy and restore it on exit")
	cmd.Flags().StringVar(&tools, "tools-dir", cfg.ToolsDir, "trusted copy-launch scripts directory")
	cmd.Flags().DurationVar(&consent, "consent-timeout", 2*time.Minute, "limit for explicit portal selection")
	return cmd
}

func newLaunchCommand(cfg *config) *cobra.Command {
	return &cobra.Command{Use: "launch COPY", Short: "Ask the running adapter to launch its prepared Upwork copy", Args: cobra.MaximumNArgs(1), Annotations: map[string]string{"config": "true"}, RunE: func(c *cobra.Command, args []string) error {
		ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
		defer cancel()
		if err := labrun.LaunchUpwork(ctx, copyArgument(args, cfg)); err != nil {
			return err
		}
		fmt.Fprintln(c.OutOrStdout(), "Upwork process started by the adapter. Check its terminal and the application window; no timer was started by wayup.")
		return nil
	}}
}
