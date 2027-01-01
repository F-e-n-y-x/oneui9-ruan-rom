package main

import (
	"strings"
	"testing"
	"time"
)

// What fastboot 37 really prints for this tablet. "Sending" stands without a line end until the piece has arrived.
func TestProgressFollowsTheRealFastbootOutput(t *testing.T) {
	now := time.Unix(1000, 0)
	var last Progress
	tr := &tracker{label: "Writing the system", size: 1000 << 10, total: 2000 << 10, now: func() time.Time { return now },
		show: func(p Progress) { last = p }}
	tr.feed("Fetching super (offset=0, size=100000)             FAILED (fetch:super: remote: 'unknown command')\nWarning: skip copying\n")
	if tr.tick(); last.Done != 0 {
		t.Fatalf("nothing was sent yet: %+v", last)
	}
	tr.feed("Sending sparse 'super' 1/2 (400 KB)            ")
	now = now.Add(10 * time.Second)
	if tr.tick(); last.Done >= 400<<10 {
		t.Errorf("an unfinished piece is counted as done: %+v", last)
	}
	tr.feed("OKAY [ 10.000s]\nWriting 'super'       OKAY [  0.006s]\n")
	if tr.tick(); last.Done != 400<<10 {
		t.Errorf("after piece 1: %+v", last)
	}
	tr.feed("Sending sparse 'su")
	tr.feed("per' 2/2 (600 KB)    ") // a line can arrive in two parts
	now = now.Add(5 * time.Second)
	if tr.tick(); last.Done <= 550<<10 || last.Done >= 650<<10 {
		t.Errorf("5 s into piece 2 at 40 KB/s, want about 600 KB: %+v", last)
	}
	if last.Left < 25*time.Second || last.Left > 50*time.Second {
		t.Errorf("1400 KB at 40 KB/s is 35 s: %v", last.Left)
	}
	now = now.Add(10 * time.Minute)
	if tr.tick(); last.Done >= 1000<<10 || !strings.Contains(last.Note, "do not unplug") {
		t.Errorf("a silent tablet must not look finished, and needs a word: %+v", last)
	}
	tr.feed("OKAY [600.000s]\nFinished. Total time: 610s\n")
	if tr.tick(); last.Done != 1000<<10 {
		t.Errorf("image finished: %+v", last)
	}
}

func TestBarText(t *testing.T) {
	for _, c := range []struct {
		p    Progress
		want string
	}{
		{Progress{Label: "Writing", Done: 0, Total: 100}, "0%"},
		{Progress{Label: "Writing", Done: 50, Total: 100}, "50%"},
		{Progress{Label: "Writing", Done: 999, Total: 1000}, "99%"}, // never 100 before the end
		{Progress{Label: "Writing", Done: 100, Total: 100}, "100%"},
		{Progress{Label: "Writing", Done: 300, Total: 100}, "100%"},
		{Progress{Label: "Writing", Done: 3_500_000_000, Total: 7_000_000_000, Left: 125 * time.Second}, "3.5 of 7.0 GB"},
		{Progress{Label: "Writing", Done: 3_500_000_000, Total: 7_000_000_000, Left: 125 * time.Second}, "3 min left"},
		{Progress{Label: "Waiting for the first start", Note: "2 min"}, "2 min"},
	} {
		got := c.p.String()
		if !strings.Contains(got, c.want) {
			t.Errorf("%+v: %q lacks %q", c.p, got, c.want)
		}
		if len(got) > 79 {
			t.Errorf("%d characters do not fit an 80 column window: %q", len(got), got)
		}
	}
	half := Progress{Label: "x", Done: 50, Total: 100}.String()
	if a, b := strings.Count(half, "#"), strings.Count(half, "-"); a == 0 || a != b {
		t.Errorf("half a bar: %q", half)
	}
}

func TestTerminalBarStaysOnOneLine(t *testing.T) {
	var out, log strings.Builder
	ui := &terminal{out: &out, log: &log, tty: true}
	ui.Progress(Progress{Label: "Writing the system", Done: 50, Total: 100, Note: "a long remark"})
	ui.Progress(Progress{Label: "Writing", Done: 51, Total: 100})
	if s := out.String(); strings.Contains(s, "\n") || strings.Count(s, "\r") != 2 || strings.HasSuffix(s, "remark") {
		t.Errorf("%q", s)
	}
	ui.Say("next")
	if !strings.Contains(out.String(), "\nnext\n") {
		t.Errorf("text must start below the bar: %q", out.String())
	}
	out.Reset()
	ui = &terminal{out: &out, log: &log} // into a file or a pipe: a line for every tenth, no control characters
	for i := range int64(1001) {
		ui.Progress(Progress{Label: "Writing", Done: i, Total: 1000})
	}
	if s := out.String(); strings.Contains(s, "\r") || strings.Count(s, "\n") != 11 {
		t.Errorf("%d lines", strings.Count(s, "\n"))
	}
}
