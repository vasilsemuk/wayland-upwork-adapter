// Package labrun manages explicitly launched experimental Upwork copies.
package labrun

import (
	"io"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

type child struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

func start(cmd *exec.Cmd) (*child, error) {
	type result struct {
		child *child
		err   error
	}
	ready := make(chan result)
	go func() {
		// Linux ties Pdeathsig to the creating OS thread, not the Go process.
		// Keep that thread alive until Wait finishes to avoid killing children
		// when the Go runtime retires an otherwise idle thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
		if err := cmd.Start(); err != nil {
			ready <- result{err: err}
			return
		}
		p := &child{cmd: cmd, done: make(chan struct{})}
		ready <- result{child: p}
		p.err = cmd.Wait()
		close(p.done)
	}()
	r := <-ready
	return r.child, r.err
}
func (p *child) stop() {
	// The group also contains helpers. Wait is called exactly once.
	_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(3 * time.Second):
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
		<-p.done
	}
	// An exited group leader can leave descendants; still close that group.
	_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
}

type Options struct {
	LoginHandler      bool
	WaitForLaunch     bool
	Lab, Tools, Wayup string
	ConsentTimeout    time.Duration
	Out, Err          io.Writer
}
