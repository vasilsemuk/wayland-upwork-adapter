package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type config struct {
	ToolsDir       string `toml:"tools_dir"`
	CopyDir        string `toml:"copy_dir"`
	ConsentTimeout string `toml:"consent_timeout"`
}

func defaultConfig() config {
	cfg := config{ToolsDir: "tools/upwork-lab", CopyDir: ".upwork-connected", ConsentTimeout: "2m"}
	exe, err := os.Executable()
	if err != nil {
		return cfg
	}
	binDir := filepath.Dir(exe)
	installedTools := filepath.Join(binDir, "..", "lib", "wayup", "upwork-lab")
	if info, err := os.Stat(filepath.Join(installedTools, "profiles.js")); err == nil && info.Mode().IsRegular() {
		cfg.ToolsDir = filepath.Clean(installedTools)
		data := os.Getenv("XDG_DATA_HOME")
		if !filepath.IsAbs(data) {
			home, _ := os.UserHomeDir()
			data = filepath.Join(home, ".local", "share")
		}
		cfg.CopyDir = filepath.Join(data, "wayup", "upwork")
	} else if info, err := os.Stat(filepath.Join(binDir, "manifest.json")); err == nil && info.Mode().IsRegular() {
		cfg.CopyDir = binDir
		tools := filepath.Join(binDir, "..", "tools", "upwork-lab")
		if _, err := os.Stat(filepath.Join(tools, "profiles.js")); err == nil {
			cfg.ToolsDir = filepath.Clean(tools)
		}
	}
	return cfg
}

func copyArgument(args []string, cfg *config) string {
	if len(args) == 1 {
		return args[0]
	}
	return cfg.CopyDir
}

// Keep positional legacy invocations callable without advertising them as
// separate actions. Typos must not be interpreted as a request to start a copy.
func legacyGroup(cmd *cobra.Command, name, short string) *cobra.Command {
	run := cmd.RunE
	cmd.Use, cmd.Short = name, short
	cmd.Args = cobra.MaximumNArgs(1)
	cmd.RunE = func(c *cobra.Command, args []string) error {
		if len(args) == 0 {
			return c.Help()
		}
		path := args[0]
		if !strings.ContainsRune(path, filepath.Separator) && !strings.HasPrefix(path, ".") {
			info, err := os.Stat(path)
			if err != nil || !info.IsDir() {
				return fmt.Errorf("unknown %s action %q; run wayup %s --help", name, path, name)
			}
		}
		return run(c, args)
	}
	cmd.Flags().VisitAll(func(flag *pflag.Flag) { _ = cmd.Flags().MarkHidden(flag.Name) })
	return cmd
}

func NewRoot() *cobra.Command {
	var configPath string
	cfg := defaultConfig()
	root := &cobra.Command{
		Use: "wayup", Short: "Real Wayland screenshots for a managed Upwork copy",
		Long:         "Start here: check this desktop, start screen sharing, then open the prepared Upwork copy.\nThe adapter requests screen permission explicitly and never starts a tracker timer.\nDefault copy: " + cfg.CopyDir + " (override with COPY or copy_dir in TOML).",
		Example:      "  wayup check                  # Check this environment and the installed Upwork build\n  wayup adapter start          # Terminal A: authorize a monitor and wait\n  wayup upwork launch          # Terminal B: open Upwork using that adapter",
		SilenceUsage: true, SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// Internal IPC, browser callbacks and recovery do not depend on TOML.
			// A typo in the user's config must not prevent restoring the login handler.
			if cmd.Annotations["config"] != "true" || (cmd.HasSubCommands() && len(args) == 0 && cmd.Name() != "check" && cmd.Name() != "diagnose") {
				return nil
			}
			if configPath == "" {
				if dir, err := os.UserConfigDir(); err == nil {
					configPath = filepath.Join(dir, "wayup", "config.toml")
				}
			}
			if configPath != "" {
				data, err := os.ReadFile(configPath)
				if err != nil {
					if !errors.Is(err, os.ErrNotExist) || cmd.Flags().Changed("config") {
						return err
					}
				} else if err = toml.Unmarshal(data, &cfg); err != nil {
					return fmt.Errorf("config: %w", err)
				}
			}
			return nil
		},
	}
	root.PersistentFlags().StringVar(&configPath, "config", "", "TOML configuration (start, launch and compatibility checks)")
	root.CompletionOptions.DisableDefaultCmd = true
	adapter := legacyGroup(newConnectedCommand(&cfg, true, true), "adapter", "Start screen sharing before opening Upwork")
	start := newConnectedCommand(&cfg, true, true)
	start.Use, start.Short = "start [COPY]", "Authorize a monitor and wait for Upwork; Ctrl+C stops the adapter"
	adapter.AddCommand(start)
	upwork := legacyGroup(newConnectedCommand(&cfg, false, false), "upwork", "Launch the prepared Upwork copy")
	launch := newLaunchCommand(&cfg)
	launch.Use = "launch [COPY]"
	run := newConnectedCommand(&cfg, false, true)
	run.Use, run.Short = "run [COPY]", "Start capture and Upwork together (combined workflow)"
	upwork.AddCommand(launch, run)
	check := newCheckCommand(&cfg)
	capture := newFrameTestCommand()
	capture.Use, capture.Short = "capture SOCKET", "Validate one JPEG from a running adapter without saving or uploading it"
	check.AddCommand(capture)
	repair := &cobra.Command{Use: "repair", Short: "Recover settings after an interrupted session"}
	login := newRestoreHandlerCommand()
	login.Use, login.Short = "login COPY", "Restore the previous upwork:// handler after the adapter has stopped"
	repair.AddCommand(login)
	root.AddCommand(adapter, upwork, check, repair)
	// Compatibility entry points used by existing launchers and profiles.
	oldLaunch := newLaunchCommand(&cfg)
	oldLaunch.Hidden = true
	oldCheck := newCheckCommand(&cfg)
	oldCheck.Use = "diagnose"
	oldCheck.Hidden = true
	oldCapture := newFrameTestCommand()
	oldCapture.Hidden = true
	oldRepair := newRestoreHandlerCommand()
	oldRepair.Hidden = true
	root.AddCommand(oldLaunch, oldCheck, oldCapture, oldRepair, newFrameServerCommand(), newBrowserCommand(), newCallbackCommand())
	return root
}
