package cron

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule is a parsed 5-field cron expression: minute hour day-of-month month day-of-week.
type Schedule struct {
	minutes map[int]bool
	hours   map[int]bool
	dom     map[int]bool
	months  map[int]bool
	dow     map[int]bool
	domStar bool
	dowStar bool
}

func Parse(expr string) (*Schedule, error) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron expression must have 5 fields")
	}
	s := &Schedule{}
	var err error
	if s.minutes, err = parseField(fields[0], 0, 59, true); err != nil {
		return nil, fmt.Errorf("minute: %w", err)
	}
	if s.hours, err = parseField(fields[1], 0, 23, true); err != nil {
		return nil, fmt.Errorf("hour: %w", err)
	}
	if s.dom, err = parseField(fields[2], 1, 31, false); err != nil {
		return nil, fmt.Errorf("day-of-month: %w", err)
	}
	if s.months, err = parseField(fields[3], 1, 12, false); err != nil {
		return nil, fmt.Errorf("month: %w", err)
	}
	if s.dow, err = parseField(fields[4], 0, 7, false); err != nil {
		return nil, fmt.Errorf("day-of-week: %w", err)
	}
	if s.dow[7] {
		s.dow[0] = true
	}
	s.domStar = strings.TrimSpace(fields[2]) == "*"
	s.dowStar = strings.TrimSpace(fields[4]) == "*"
	return s, nil
}

func parseField(field string, min, max int, isMinuteOrHour bool) (map[int]bool, error) {
	out := map[int]bool{}
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty term")
		}
		step := 1
		rangePart := part
		if strings.Contains(part, "/") {
			bits := strings.SplitN(part, "/", 2)
			rangePart = bits[0]
			var err error
			step, err = strconv.Atoi(bits[1])
			if err != nil || step <= 0 {
				return nil, fmt.Errorf("invalid step %q", bits[1])
			}
		}
		var lo, hi int
		if rangePart == "*" {
			lo, hi = min, max
		} else if strings.Contains(rangePart, "-") {
			bits := strings.SplitN(rangePart, "-", 2)
			var err error
			lo, err = strconv.Atoi(bits[0])
			if err != nil {
				return nil, fmt.Errorf("invalid value %q", rangePart)
			}
			hi, err = strconv.Atoi(bits[1])
			if err != nil {
				return nil, fmt.Errorf("invalid range %q", rangePart)
			}
		} else {
			v, err := strconv.Atoi(rangePart)
			if err != nil {
				return nil, fmt.Errorf("invalid value %q", rangePart)
			}
			if strings.Contains(part, "/") {
				lo = v
				hi = max
			} else {
				lo, hi = v, v
			}
		}
		if lo < min || hi > max || lo > hi {
			return nil, fmt.Errorf("value out of range %q", part)
		}
		for v := lo; v <= hi; v += step {
			out[v] = true
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no values")
	}
	return out, nil
}

func (s *Schedule) dayMatches(t time.Time) bool {
	domMatch := s.dom[t.Day()]
	dowMatch := s.dow[int(t.Weekday())]
	if s.domStar && s.dowStar {
		return true
	}
	if s.domStar {
		return dowMatch
	}
	if s.dowStar {
		return domMatch
	}
	return domMatch || dowMatch
}

// Next returns the next activation strictly after t, in t's location.
func (s *Schedule) Next(t time.Time) time.Time {
	limit := t.AddDate(5, 0, 0)
	cur := t.Truncate(time.Minute).Add(time.Minute)
	for i := 0; i < 5*366*24*60 && cur.Before(limit); i++ {
		if !s.months[int(cur.Month())] {
			cur = time.Date(cur.Year(), cur.Month()+1, 1, 0, 0, 0, 0, cur.Location())
			continue
		}
		if !s.dayMatches(cur) {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day()+1, 0, 0, 0, 0, cur.Location())
			continue
		}
		if !s.hours[cur.Hour()] {
			cur = cur.Add(time.Hour - time.Duration(cur.Minute())*time.Minute)
			cur = cur.Truncate(time.Hour)
			continue
		}
		if !s.minutes[cur.Minute()] {
			cur = cur.Add(time.Minute)
			continue
		}
		return cur
	}
	return time.Time{}
}

// TooFrequent reports whether any two consecutive activations can occur
// strictly less than minMinutes apart (1..60).
func (s *Schedule) TooFrequent(minMinutes int) bool {
	if minMinutes <= 1 {
		return false
	}
	var mins []int
	for m := 0; m < 60; m++ {
		if s.minutes[m] {
			mins = append(mins, m)
		}
	}
	if len(mins) == 0 {
		return false
	}
	for i := 1; i < len(mins); i++ {
		if mins[i]-mins[i-1] < minMinutes {
			return true
		}
	}
	if 60-mins[len(mins)-1]+mins[0] >= minMinutes {
		return false
	}
	for h := 0; h < 23; h++ {
		if s.hours[h] && s.hours[h+1] {
			return true
		}
	}
	if !s.hours[23] || !s.hours[0] {
		return false
	}
	// Span 8 years (covering leap years and every weekday/date combination).
	prev := false
	for d := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() < 2032; d = d.AddDate(0, 0, 1) {
		match := s.months[int(d.Month())] && s.dayMatches(d)
		if match && prev {
			return true
		}
		prev = match
	}
	return false
}
