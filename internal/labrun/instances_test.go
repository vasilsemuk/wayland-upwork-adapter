package labrun

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRefuseOtherUpwork(t *testing.T) {
	proc := t.TempDir()
	os.Mkdir(filepath.Join(proc, "123"), 0700)
	os.Symlink("/opt/Upwork/upwork", filepath.Join(proc, "123", "exe"))
	if e := ensureNoOtherUpwork(proc); e == nil {
		t.Fatal("existing Upwork accepted")
	}
	os.Remove(filepath.Join(proc, "123", "exe"))
	os.Symlink("/usr/bin/other", filepath.Join(proc, "123", "exe"))
	if e := ensureNoOtherUpwork(proc); e != nil {
		t.Fatal(e)
	}
}
