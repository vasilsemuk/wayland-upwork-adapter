package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvalidCaptureOptionsFailBeforePortal(t *testing.T) {
	for _, args := range [][]string{{"ipc-serve", "--consent-timeout", "0s"}, {"ipc-serve", "--max-age", "3m"}, {"ipc-serve", "--persistent"}, {"ipc-test", "--timeout", "0s", "/unused/socket"}, {"upwork", "--consent-timeout", "0s", "/unused/copy"}, {"adapter", "--consent-timeout", "0s", "/unused/copy"}} {
		root := NewRoot()
		root.SetArgs(args)
		if err := root.Execute(); err == nil {
			t.Fatalf("accepted invalid options: %v", args)
		}
	}
}

func TestConfigConsentTimeout(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(file, []byte("consent_timeout = 'invalid'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	root := NewRoot()
	root.SetArgs([]string{"--config", file, "upwork", "/unused/copy"})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "config consent_timeout") {
		t.Fatalf("invalid TOML option not checked: %v", err)
	}
	// An explicit CLI flag overrides the TOML value, and zero fails before launch.
	root = NewRoot()
	root.SetArgs([]string{"--config", file, "upwork", "--consent-timeout", "0s", "/unused/copy"})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "consent timeout must be positive") {
		t.Fatalf("flag did not override config: %v", err)
	}
}

func TestRecoveryAndInternalIPCDoNotLoadUnrelatedConfig(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "broken.toml")
	if err := os.WriteFile(cfg, []byte("invalid = ["), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"repair", "login", t.TempDir()}, {"restore-login-handler", t.TempDir()}, {"ipc-serve", "--consent-timeout", "0s"}} {
		root := NewRoot()
		root.SetArgs(append([]string{"--config", cfg}, args...))
		if err := root.Execute(); err == nil || strings.Contains(err.Error(), "config:") {
			t.Fatalf("recovery/IPC blocked by unrelated config: %v", err)
		}
	}
}
