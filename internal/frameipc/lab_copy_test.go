package frameipc

import (
	"os"
	"os/exec"
	"testing"
)

func TestLabCopyPatchOffline(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the optional isolated-copy test")
	}
	if _, err := os.Stat("/opt/Upwork/resources/app.asar"); err != nil {
		t.Skip("installed Upwork ASAR unavailable")
	}
	cmd := exec.Command(node, "../../tools/upwork-lab/test-patch.js")
	if out, err := cmd.CombinedOutput(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 77 {
			t.Skip("installed ASAR has no reviewed compatibility profile")
		}
		t.Fatalf("offline copy test: %v\n%s", err, out)
	}
}
