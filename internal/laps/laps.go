// Package laps times the parts of a start, for the log.
package laps

import (
	"strings"
	"time"
)

// Laps are how long the parts of a start took, one after another: which of them a slow one was
// slow in.
type Laps struct {
	began, last time.Time
	parts       []string
}

func New() *Laps {
	now := time.Now()
	return &Laps{began: now, last: now}
}

// End: the part called name, begun as the one before it ended, is over.
func (l *Laps) End(name string) {
	now := time.Now()
	l.parts = append(l.parts, name+" "+now.Sub(l.last).Round(time.Millisecond).String())
	l.last = now
}

func (l *Laps) String() string {
	return l.last.Sub(l.began).Round(time.Millisecond).String() + ": " + strings.Join(l.parts, ", ")
}
