package main

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Progress is one state of the bar. Total 0: only the label and the note, for work of unknown length.
type Progress struct {
	Label       string
	Done, Total int64
	Left        time.Duration // 0: not known yet
	Note        string        // shown instead of sizes and time
}

func (p Progress) Percent() int64 {
	if p.Total <= 0 {
		return 0
	}
	return max(0, min(p.Done, p.Total)) * 100 / p.Total
}

const lineWidth = 79 // one less than the smallest usual window: a full line would wrap and the bar would scroll

func (p Progress) String() string {
	s := p.Label
	if p.Total > 0 {
		n := int(p.Percent() / 5)
		s = fmt.Sprintf("%-23s [%s%s] %3d%%", p.Label, strings.Repeat("#", n), strings.Repeat("-", 20-n), p.Percent())
	}
	switch {
	case p.Note != "":
		s += "  " + p.Note
	case p.Total >= 100<<20:
		s += fmt.Sprintf("  %.1f of %.1f GB", float64(min(p.Done, p.Total))/1e9, float64(p.Total)/1e9)
		if p.Left > 0 {
			s += fmt.Sprintf(", %d min left", int(math.Ceil(p.Left.Minutes())))
		}
	}
	return s[:min(len(s), lineWidth)]
}

var sending = regexp.MustCompile(`^Sending (?:sparse )?'[^']+'(?: \d+/\d+)? \((\d+) KB\)`)

// tracker turns fastboot's output into progress. fastboot says how big a piece is when it starts and OKAY when it has arrived; in
// between the speed so far gives an estimate, which never reaches the end of the piece.
type tracker struct {
	label       string
	base        int64 // written before this image
	size, total int64 // this image, and everything
	show        func(Progress)
	now         func() time.Time

	mu         sync.Mutex
	line       string
	sent       int64 // finished pieces
	busy       time.Duration
	piece      int64
	pieceStart time.Time
	heard      time.Time
}

const quiet = 45 * time.Second // a piece takes about 10 s

func (t *tracker) feed(chunk string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.heard = t.now()
	t.line += chunk
	for {
		l, rest, whole := strings.Cut(t.line, "\n")
		if m := sending.FindStringSubmatch(l); m != nil && t.piece == 0 {
			kb, _ := strconv.ParseInt(m[1], 10, 64)
			t.piece, t.pieceStart = kb<<10, t.heard
		}
		if !whole {
			return
		}
		if t.piece > 0 && strings.HasPrefix(l, "Sending") {
			if strings.Contains(l, "OKAY") {
				t.sent += t.piece
				t.busy += t.heard.Sub(t.pieceStart)
			}
			t.piece = 0
		}
		t.line = rest
	}
}

func (t *tracker) tick() {
	t.mu.Lock()
	now := t.now()
	if t.heard.IsZero() {
		t.heard = now
	}
	rate := 30e6 // bytes per second, until the first piece has been measured
	if t.busy > 0 {
		rate = float64(t.sent) / t.busy.Seconds()
	}
	done := t.sent
	if t.piece > 0 {
		done += min(t.piece*95/100, int64(rate*now.Sub(t.pieceStart).Seconds()))
	}
	p := Progress{Label: t.label, Done: t.base + min(done, t.size), Total: t.total}
	if t.busy > 0 {
		p.Left = time.Duration(float64(p.Total-p.Done) / rate * float64(time.Second))
	}
	if now.Sub(t.heard) > quiet {
		p.Note = "busy, do not unplug"
	}
	t.mu.Unlock()
	t.show(p)
}

// every calls f now and then until the returned function is called, which waits for the last call.
func every(d time.Duration, f func()) (stop func()) {
	end, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		tick := time.NewTicker(d)
		defer tick.Stop()
		for {
			select {
			case <-end:
				return
			case <-tick.C:
				f()
			}
		}
	}()
	return func() { close(end); <-ended }
}
