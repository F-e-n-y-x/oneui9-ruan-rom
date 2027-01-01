package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// People attach the log and copy the last message into public reports.
func TestTheSerialNumberIsNeverShownOrLogged(t *testing.T) {
	const serial = "abc123serial"
	var file, screen bytes.Buffer
	log := &private{w: &file}
	ui := &terminal{out: &screen, log: log}
	fprint(log, []string{"-s", serial, "flash", "super", "super.img"}, "FAILED (device "+serial+" is gone)\n", errors.New("lost "+serial))
	ui.Say("That did not work (device " + serial + " is gone).")
	for name, text := range map[string]string{"log": file.String(), "screen": screen.String()} {
		if strings.Contains(text, serial) || !strings.Contains(text, "<tablet>") {
			t.Errorf("%s: %q", name, text)
		}
	}
}
