package main

import (
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
)

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	setConsoleMode = kernel32.NewProc("SetConsoleMode")
	setThreadState = kernel32.NewProc("SetThreadExecutionState")
)

const (
	createNoWindow   = 0x08000000
	quickEdit        = 0x0040
	extendedFlags    = 0x0080
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

// A console of its own: neither Ctrl+C nor closing the installer's window reaches fastboot, which then finishes its current write.
func detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | createNoWindow}
}

func shield() { signal.Ignore(os.Interrupt) }

// prepareConsole switches off QuickEdit: with it, one click into the window stops the program at its next output, in the middle of a write.
func prepareConsole() {
	h, err := syscall.GetStdHandle(syscall.STD_INPUT_HANDLE)
	var mode uint32
	if err == nil && syscall.GetConsoleMode(h, &mode) == nil {
		setConsoleMode.Call(uintptr(h), uintptr(mode&^quickEdit|extendedFlags))
	}
}

// keepAwake: the request belongs to a thread, so one thread is kept for it.
func keepAwake() (release func(), ok bool) {
	started, end, ended := make(chan bool), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		r, _, _ := setThreadState.Call(esContinuous | esSystemRequired)
		started <- r != 0
		<-end
		setThreadState.Call(esContinuous)
	}()
	ok = <-started
	return func() { close(end); <-ended }, ok
}

// lock opens the file without sharing; Windows closes it when the program ends in any way.
func lock(path string) (release func(), err error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return func() { syscall.CloseHandle(h) }, nil
}
