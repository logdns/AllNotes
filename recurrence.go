package main

import (
	"encoding/json"
	"errors"
	"time"
)

// Once is an absolute instant (and retains the old JSON string format).
// A series is a local wall clock and a calendar rule, never a fixed duration.
type reminder struct {
	At     time.Time `json:"-"`
	Repeat string    `json:"repeat"`
	Minute int       `json:"minute"`
	Days   uint8     `json:"days,omitempty"` // bit 0 = Sunday
	Day    int       `json:"day,omitempty"`  // 0 = last day
}

const (
	daily       = "daily"
	weekdays    = "weekdays"
	weekends    = "weekends"
	weekly      = "weekly"
	monthly     = "monthly"
	monthWindow = 6
)

func (r reminder) mask() uint8 {
	switch r.Repeat {
	case daily:
		return 127
	case weekdays:
		return 0b0111110
	case weekends:
		return 0b1000001
	case weekly:
		return r.Days
	}
	return 0
}

func (r reminder) valid() bool {
	if r.Repeat == "" {
		return !r.At.IsZero()
	}
	if r.Minute < 0 || r.Minute >= 1440 || !r.At.IsZero() {
		return false
	}
	if r.Repeat == monthly {
		return r.Days == 0 && r.Day >= 0 && r.Day <= 31
	}
	return r.Day == 0 && r.mask() > 0 && r.mask() <= 127 && (r.Repeat == weekly || r.Days == 0)
}

type seriesJSON reminder

func (r reminder) MarshalJSON() ([]byte, error) {
	if r.Repeat == "" {
		return r.At.MarshalJSON()
	}
	return json.Marshal(seriesJSON(r))
}
func (r *reminder) UnmarshalJSON(b []byte) error {
	var v reminder
	if len(b) > 0 && b[0] == '"' {
		if err := v.At.UnmarshalJSON(b); err != nil {
			return err
		}
	} else {
		var raw struct {
			Repeat string
			Minute *int
			Days   uint8
			Day    int
		}
		if err := json.Unmarshal(b, &raw); err != nil {
			return err
		}
		if raw.Minute == nil {
			return errors.New("missing reminder clock")
		}
		v = reminder{Repeat: raw.Repeat, Minute: *raw.Minute, Days: raw.Days, Day: raw.Day}
	}
	if !v.valid() {
		return errors.New("invalid reminder rule")
	}
	*r = v
	return nil
}

// next is strictly after now for a series. A missed one-shot stays overdue.
// Use calendar dates to avoid drifting after DST and never roll e.g. Feb 31 into March.
func (r reminder) next(now time.Time) time.Time {
	if r.Repeat == "" {
		return r.At
	}
	y, m, d := now.Date()
	for i := 0; i < 24; i++ {
		var day time.Time
		if r.Repeat == monthly {
			last := time.Date(y, m+time.Month(i)+1, 0, 12, 0, 0, 0, time.UTC)
			if r.Day > last.Day() {
				continue
			}
			day = last
			if r.Day != 0 {
				day = last.AddDate(0, 0, r.Day-last.Day())
			}
		} else {
			day = time.Date(y, m, d+i, 12, 0, 0, 0, time.UTC)
			if r.mask()&(1<<day.Weekday()) == 0 {
				continue
			}
		}
		at := time.Date(day.Year(), day.Month(), day.Day(), r.Minute/60, r.Minute%60, 0, 0, now.Location())
		if at.After(now) && at.Day() == day.Day() && at.Hour()*60+at.Minute() == r.Minute {
			return at
		}
	}
	return time.Time{}
}
