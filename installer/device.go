package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// tools runs the real fastboot and adb.
type tools struct {
	fastboot, adb string
	log           io.Writer
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

var versionLine = regexp.MustCompile(`version (\d+)\.`)

// findTools looks beside the installer first, then in PATH. Old fastboot versions fail on images of this size.
func findTools(dir string, log io.Writer) (*tools, error) {
	t := &tools{log: log}
	for _, c := range []string{filepath.Join(dir, "platform-tools", exe("fastboot")), exe("fastboot")} {
		p, err := exec.LookPath(c)
		if err != nil {
			continue
		}
		out, _ := exec.Command(p, "--version").CombinedOutput()
		m := versionLine.FindSubmatch(out)
		if m == nil {
			continue
		}
		if v, _ := strconv.Atoi(string(m[1])); v < minFastboot {
			continue
		}
		t.fastboot = p
		break
	}
	if t.fastboot == "" {
		return nil, errNoTools
	}
	if p := filepath.Join(filepath.Dir(t.fastboot), exe("adb")); fileExists(p) {
		t.adb = p
	} else {
		t.adb, _ = exec.LookPath(exe("adb"))
	}
	return t, nil
}

const minFastboot = 33

var errNoTools = errors.New("fastboot is missing")

func fileExists(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }

func (t *tools) run(limit time.Duration, live func(string), bin string, args ...string) (string, error) {
	if bin == "" {
		return "", errors.New("program not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	detach(cmd) // Ctrl+C in the window must not kill fastboot in the middle of a write
	cmd.WaitDelay = 5 * time.Second
	r, w := io.Pipe()
	cmd.Stdout, cmd.Stderr = w, w
	var all bytes.Buffer
	done := make(chan struct{})
	go func() {
		defer close(done)
		b := make([]byte, 4<<10)
		for {
			n, err := r.Read(b)
			if n > 0 {
				s := strings.ReplaceAll(string(b[:n]), "\r", "")
				all.WriteString(s)
				if live != nil {
					live(s)
				}
			}
			if err != nil {
				return
			}
		}
	}()
	if live != nil { // a write: say so now, the full output follows only when it has ended
		fmt.Fprintln(t.log, time.Now().Format("15:04:05"), "started:", args[min(2, len(args)-1)], args[min(3, len(args)-1)])
	}
	err := cmd.Run()
	w.Close()
	<-done
	if ctx.Err() != nil {
		err = errors.New("no answer from the tablet")
	}
	out := all.String()
	fprint(t.log, args, out, err)
	return out, err
}

func (t *tools) Fastboot(limit time.Duration, live func(string), args ...string) (string, error) {
	return t.run(limit, live, t.fastboot, args...)
}

func (t *tools) ADB(limit time.Duration, args ...string) (string, error) {
	return t.run(limit, nil, t.adb, args...)
}
