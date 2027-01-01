package main

import (
	"io"
	"slices"
	"strings"
	"sync"
)

// private is the log file. It replaces every serial number a command was sent to, so the file can be shared.
type private struct {
	w   io.Writer
	mu  sync.Mutex
	ids []string
}

func (p *private) hide(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if id != "" && !slices.Contains(p.ids, id) {
		p.ids = append(p.ids, id, "<tablet>")
	}
}

func (p *private) clean(s string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strings.NewReplacer(p.ids...).Replace(s)
}

func (p *private) Write(b []byte) (int, error) {
	if _, err := io.WriteString(p.w, p.clean(string(b))); err != nil {
		return 0, err
	}
	return len(b), nil
}
