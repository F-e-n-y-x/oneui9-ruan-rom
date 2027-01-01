package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// noteFile says that a write was started and not finished. A tablet cut off in the middle does not start, so it cannot be asked
// what is on it; the note lets the same update go on without erasing.
const noteFile = "unfinished.json"

type note struct {
	Package string `json:"package"`
	Tablet  string `json:"tablet"` // a hash: the file may be sent along when asking for help
	Mode    Mode   `json:"mode"`
	Build   int    `json:"build"`
}

func (in *Installer) tabletHash() string {
	h := sha256.Sum256([]byte("one ui installer " + in.serial))
	return hex.EncodeToString(h[:4])
}

func (in *Installer) readNote() *note {
	b, err := os.ReadFile(filepath.Join(in.Pkg.Dir, noteFile))
	n := &note{}
	if err != nil || json.Unmarshal(b, n) != nil || n.Package != in.Pkg.ID || (n.Mode != Install && n.Mode != Update) {
		return nil
	}
	return n
}

func (in *Installer) saveNote(mode Mode) error {
	b, _ := json.Marshal(note{in.Pkg.ID, in.tabletHash(), mode, in.Pkg.Build})
	p := filepath.Join(in.Pkg.Dir, noteFile)
	f, err := os.Create(p)
	if err == nil {
		_, err = f.Write(b)
		if e := f.Sync(); err == nil { // it must survive a power cut
			err = e
		}
		if e := f.Close(); err == nil {
			err = e
		}
	}
	if err != nil {
		return fmt.Errorf("the file %s cannot be written beside the installer (%v). Is the disk full?", noteFile, err)
	}
	return nil
}

func (in *Installer) dropNote() { os.Remove(filepath.Join(in.Pkg.Dir, noteFile)) }

// connected lists the serial numbers fastboot sees.
func (in *Installer) connected() (found []string) {
	out, _ := in.Dev.Fastboot(short, nil, "devices")
	for l := range strings.SplitSeq(out, "\n") {
		if f := strings.Fields(l); len(f) >= 2 && f[1] == "fastboot" {
			found = append(found, f[0])
		}
	}
	return found
}

// reconnect waits until the same tablet answers again, for example after a loose cable.
func (in *Installer) reconnect() bool {
	for end, told := time.Now().Add(in.Wait), false; ; time.Sleep(in.Poll) {
		for _, s := range in.connected() {
			if s == in.serial {
				return true
			}
		}
		if time.Now().After(end) {
			return false
		}
		if !told {
			told = true
			in.UI.Say("The tablet is not reachable. Leave it on the FASTBOOT screen and connect the cable again, or use another USB port. Waiting for it.")
		}
	}
}

// BootError: everything was written, but the tablet went back to FASTBOOT instead of starting.
type BootError struct{}

func (*BootError) Error() string {
	return "everything was written, but the tablet came back to FASTBOOT instead of starting"
}

// watchStart looks whether the new system starts. Not knowing is normal (USB debugging can be off) and is said as such.
func (in *Installer) watchStart() error {
	if in.Boot <= 0 {
		return nil
	}
	in.UI.Say("The tablet restarts. The first start can take 10 minutes on the logo. Leave it connected, so the installer can see whether it starts.")
	start, left := time.Now(), false
	for time.Since(start) < in.Boot {
		in.UI.Progress(Progress{Label: "Waiting for the start", Note: time.Since(start).Round(time.Second).String()})
		here := len(in.connected()) > 0
		if here && left {
			return &BootError{}
		}
		left = left || !here
		if out, err := in.Dev.ADB(short, "devices"); err == nil && left {
			for l := range strings.SplitSeq(out, "\n") {
				if f := strings.Fields(l); len(f) >= 2 && f[0] == in.serial {
					in.UI.Say("Android is starting: the tablet answers over USB. Finish on the tablet itself.")
					return nil
				}
			}
		}
		time.Sleep(3 * in.Poll)
	}
	if !left {
		in.UI.Say("The tablet is still on the FASTBOOT screen. Hold the power button until it restarts.")
		return nil
	}
	in.UI.Say("The installer cannot see from here whether the tablet has started. Look at its screen. If it is still on the logo after 20 minutes, " +
		"read \"The tablet does not start\" in README.txt.")
	return nil
}
