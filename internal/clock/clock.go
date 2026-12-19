// Package clock is the server's idea of "now".
//
// Everything that depends on time (daily rewards, cooldowns, events) asks a
// Clock instead of calling time.Now, so tests can pick any moment.
package clock

import (
	"time"
	_ "time/tzdata" // carry the time zone database, so zones work on any computer
)

// Clock tells the time in the player's zone.
type Clock interface {
	Now() time.Time
}

// System is the computer's clock, shown in the given zone.
type System struct{ Location *time.Location }

// Now returns the current time.
func (s System) Now() time.Time { return time.Now().In(s.Location) }

// Fixed always returns the same moment. Use it in tests.
type Fixed struct{ T time.Time }

// Now returns the fixed moment.
func (f *Fixed) Now() time.Time { return f.T }

// Advance moves a fixed clock forward.
func (f *Fixed) Advance(d time.Duration) { f.T = f.T.Add(d) }

// DayKey names the player's calendar day, like "2026-12-17". Daily rewards
// store the key of the day they were given, so moving the clock back can never
// give the same day twice.
func DayKey(t time.Time) string { return t.Format("2006-01-02") }
