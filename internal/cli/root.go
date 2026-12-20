package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"
)

type config struct {
	ToolsDir       string `toml:"tools_dir"`
	ConsentTimeout string `toml:"consent_timeout"`
}

func NewRoot() *cobra.Command {
	var configPath string
	cfg := config{ToolsDir: "tools/upwork-lab", ConsentTimeout: "2m"}
	root := &cobra.Command{Use: "wayup", Short: "Wayland screenshot adapter for a fingerprint-checked Upwork copy", SilenceUsage: true, SilenceErrors: true, PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if configPath == "" {
			if dir, e := os.UserConfigDir(); e == nil {
				configPath = filepath.Join(dir, "wayup", "config.toml")
			}
		}
		if configPath != "" {
			b, e := os.ReadFile(configPath)
			if e != nil {
				if !errors.Is(e, os.ErrNotExist) || cmd.Flags().Changed("config") {
					return e
				}
			} else if e = toml.Unmarshal(b, &cfg); e != nil {
				return fmt.Errorf("config: %w", e)
			}
		}
		return nil
	}}
	root.PersistentFlags().StringVar(&configPath, "config", "", "TOML config file")
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(newDiagnoseCommand(), newFrameServerCommand(), newFrameTestCommand(), newConnectedCommand(&cfg, false), newConnectedCommand(&cfg, true), newLaunchCommand(), newBrowserCommand(), newCallbackCommand(), newRestoreHandlerCommand())
	return root
}
