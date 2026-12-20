package hyprland

import (
	"fmt"
	"os"
	"path/filepath"
)

func hyprSocket(name string) (string, error) {
	r, s := os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	if r == "" || s == "" || filepath.Base(s) != s || s == "." || s == ".." {
		return "", fmt.Errorf("Hyprland runtime directory or instance signature missing/invalid")
	}
	return filepath.Join(r, "hypr", s, name), nil
}
