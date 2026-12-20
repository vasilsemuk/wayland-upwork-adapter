package labrun

import (
	"bufio"
	"io"
	"os/exec"
	"testing"
	"time"
)

func TestStopProcessGroup(t *testing.T) {
	// The shell and its long-running child must both release inherited stdout.
	cmd := exec.Command("sh", "-c", "sleep 60 & printf 'ready\\n'; wait")
	reader, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	p, e := start(cmd)
	if e != nil {
		t.Fatal(e)
	}
	buffered := bufio.NewReader(reader)
	ready := make(chan string, 1)
	go func() { line, _ := buffered.ReadString('\n'); ready <- line }()
	select {
	case line := <-ready:
		if line != "ready\n" {
			p.stop()
			t.Fatalf("unexpected ready signal %q", line)
		}
	case <-time.After(time.Second):
		p.stop()
		t.Fatal("child process did not become ready")
	}
	finished := make(chan struct{})
	go func() { io.Copy(io.Discard, buffered); close(finished) }()
	p.stop()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("descendant retained stdout after group shutdown")
	}
	select {
	case <-p.done:
	default:
		t.Fatal("child not reaped")
	}
}
