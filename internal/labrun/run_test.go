package labrun

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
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

func TestChildStopsWhenSupervisorDies(t *testing.T) {
	if os.Getenv("WAYUP_TEST_PARENT_DEATH") == "1" {
		p, err := start(exec.Command("sleep", "30"))
		if err != nil {
			t.Fatal(err)
		}
		// Yield the calling goroutine while the child remains supervised.
		for i := 0; i < 10; i++ {
			runtime.Gosched()
		}
		if err := os.WriteFile(os.Getenv("WAYUP_TEST_CHILD_PID"), []byte(strconv.Itoa(p.cmd.Process.Pid)), 0600); err != nil {
			t.Fatal(err)
		}
		select {}
	}
	pidFile := t.TempDir() + "/child.pid"
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	parent := exec.Command(exe, "-test.run=^TestChildStopsWhenSupervisorDies$")
	parent.Env = append(os.Environ(), "WAYUP_TEST_PARENT_DEATH=1", "WAYUP_TEST_CHILD_PID="+pidFile)
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { parent.Process.Kill(); parent.Wait() }()
	var pid int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(pidFile); err == nil {
			pid, err = strconv.Atoi(string(data))
			if err == nil {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pid == 0 {
		t.Fatal("supervisor did not publish its child PID")
	}
	defer syscall.Kill(-pid, syscall.SIGKILL)
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		t.Fatalf("child exited while its supervisor was alive: %v", err)
	}
	if i := strings.LastIndex(string(data), ") "); i >= 0 && strings.HasPrefix(string(data[i+2:]), "Z ") {
		t.Fatal("child died before the supervisor was killed")
	}
	if err := parent.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if os.IsNotExist(err) {
			return
		}
		// An orphan may await reaping by the test environment's PID 1.
		if i := strings.LastIndex(string(data), ") "); err == nil && i >= 0 {
			if strings.HasPrefix(string(data[i+2:]), "Z ") {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("child retained a live process after its supervisor was killed")
}
