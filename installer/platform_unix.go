//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"
)

// Own process group: Ctrl+C in the window must not reach fastboot.
func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// shield keeps a write going when Ctrl+C is pressed or the terminal window is closed. fastboot inherits it.
func shield() { signal.Ignore(os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGPIPE) }

func prepareConsole() {}

// keepAwake stops the computer from going to sleep by itself. It ends with the installer, also after a crash.
func keepAwake() (release func(), ok bool) {
	c := exec.Command("systemd-inhibit", "--what=sleep:idle", "--who=One UI installer", "--why=Writing a tablet", "cat")
	if runtime.GOOS == "darwin" {
		c = exec.Command("caffeinate", "-i", "-s", "-w", strconv.Itoa(os.Getpid()))
	}
	detach(c)
	hold, err := c.StdinPipe()
	if err != nil || c.Start() != nil {
		return func() {}, false
	}
	gone := make(chan struct{})
	go func() { c.Wait(); close(gone) }()
	release = func() { hold.Close(); c.Process.Kill(); <-gone }
	select {
	case <-gone: // refused, or no systemd
		return func() {}, false
	case <-time.After(500 * time.Millisecond):
		return release, true
	}
}

// lock makes sure only one installer works in this folder; the system frees it when the program ends in any way.
func lock(path string) (release func(), err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, errors.New("locked")
	}
	return func() { f.Close() }, nil
}
