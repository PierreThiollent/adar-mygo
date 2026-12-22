//go:build unix

package terminal

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

type posixPTY struct {
	*os.File
	cmd *exec.Cmd
	mu  sync.Mutex
}

func size(cols, rows int) *pty.Winsize { return &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)} }
func startPTY(file string, args []string, o StartOptions) (PTY, error) {
	cmd := exec.Command(file, args...)
	cmd.Dir = o.Dir
	cmd.Env = o.Env
	f, e := pty.StartWithSize(cmd, size(o.Cols, o.Rows))
	if e != nil {
		return nil, e
	}
	return &posixPTY{File: f, cmd: cmd}, nil
}
func (p *posixPTY) Resize(cols, rows int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return pty.Setsize(p.File, size(cols, rows))
}
func (p *posixPTY) Foreground() string {
	p.mu.Lock()
	id, e := unix.IoctlGetInt(int(p.Fd()), unix.TIOCGPGRP)
	p.mu.Unlock()
	if e != nil || id <= 0 {
		return ""
	}
	if id == p.cmd.Process.Pid {
		return p.cmd.Path
	}
	pid := strconv.Itoa(id)
	if runtime.GOOS == "linux" {
		if b, e := os.ReadFile("/proc/" + pid + "/comm"); e == nil {
			return strings.TrimSpace(string(b))
		}
		return ""
	}
	out, e := exec.Command("/bin/ps", "-p", pid, "-o", "comm=").Output()
	if e != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
func (p *posixPTY) Kill() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if id, e := unix.IoctlGetInt(int(p.Fd()), unix.TIOCGPGRP); e == nil && id > 0 && id != p.cmd.Process.Pid {
		_ = syscall.Kill(-id, syscall.SIGHUP) /* foreground job may have exited */
	}
	err := p.cmd.Process.Kill()
	p.File.Close()
	return err
}
func (p *posixPTY) Wait() (int, int) {
	_ = p.cmd.Wait() // reported by ProcessState
	p.mu.Lock()
	p.File.Close()
	p.mu.Unlock()
	if p.cmd.ProcessState == nil {
		return -1, 0
	}
	st := p.cmd.ProcessState.Sys().(syscall.WaitStatus)
	if st.Signaled() {
		return 0, int(st.Signal())
	}
	return st.ExitStatus(), 0
}
