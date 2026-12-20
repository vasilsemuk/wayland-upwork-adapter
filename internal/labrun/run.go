// Package labrun manages explicitly launched experimental Upwork copies.
package labrun

import (
	"io"
	"os/exec"
	"syscall"
	"time"
)

type child struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

func start(cmd *exec.Cmd) (*child, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &child{cmd: cmd, done: make(chan struct{})}
	go func() { p.err = cmd.Wait(); close(p.done) }()
	return p, nil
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
