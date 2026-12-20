package labrun

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func ensureNoOtherUpwork(proc string) error {
	entries, e := os.ReadDir(proc)
	if e != nil {
		return fmt.Errorf("cannot check existing Upwork processes: %w", e)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, e := strconv.Atoi(entry.Name())
		if e != nil || pid <= 0 {
			continue
		}
		st, e := os.Stat(filepath.Join(proc, entry.Name()))
		if e != nil {
			continue
		}
		owner, ok := st.Sys().(*syscall.Stat_t)
		if !ok || owner.Uid != uint32(os.Getuid()) {
			continue
		}
		exe, e := os.Readlink(filepath.Join(proc, entry.Name(), "exe"))
		if e != nil {
			continue
		}
		if filepath.Base(strings.TrimSuffix(exe, " (deleted)")) == "upwork" {
			return fmt.Errorf("Upwork is already running (PID %d); stop its timer and quit ALL Upwork copies normally before make upwork-login", pid)
		}
	}
	return nil
}
