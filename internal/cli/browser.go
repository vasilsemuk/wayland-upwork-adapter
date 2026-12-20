package cli

import (
	"context"
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/vasilsemuk/wayland-upwork-adapter/internal/desktop"
	"github.com/vasilsemuk/wayland-upwork-adapter/internal/labrun"
)

func newBrowserCommand() *cobra.Command {
	return &cobra.Command{Use: "browser-open URL", Hidden: true, Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, args []string) error {
		ctx, cancel := context.WithTimeout(c.Context(), 45*time.Second)
		defer cancel()
		return desktop.OpenBrowser(ctx, os.Getenv("WAYUP_HOST_BUS_ADDRESS"), args[0])
	}}
}
func newCallbackCommand() *cobra.Command {
	return &cobra.Command{Use: "upwork-callback COPY URL", Hidden: true, Args: cobra.ExactArgs(2), RunE: func(c *cobra.Command, args []string) error {
		return labrun.ReturnToUpwork(c.Context(), args[0], args[1])
	}}
}

func newRestoreHandlerCommand() *cobra.Command {
	return &cobra.Command{Use: "restore-login-handler COPY", Short: "Restore the user upwork:// setting after an interrupted connected login session", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, args []string) error {
		return desktop.RestoreLoginHandler(args[0])
	}}
}
