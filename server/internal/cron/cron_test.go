package cron

import (
	"testing"
	"time"
)

func TestParseAndNext(t *testing.T) {
	loc := time.UTC
	base := time.Date(2026, 12, 17, 10, 30, 15, 0, loc)
	cases := []struct {
		expr string
		want time.Time
	}{
		{"*/10 * * * *", time.Date(2026, 12, 17, 10, 40, 0, 0, loc)},
		{"*/15 * * * *", time.Date(2026, 12, 17, 10, 45, 0, 0, loc)},
		{"0 14 * * *", time.Date(2026, 12, 17, 14, 0, 0, 0, loc)},
		{"30 9 * * 1-5", time.Date(2026, 12, 18, 9, 30, 0, 0, loc)}, // Friday
		{"5 0 1 1 *", time.Date(2027, 1, 1, 0, 5, 0, 0, loc)},
	}
	for _, tc := range cases {
		sch, err := Parse(tc.expr)
		if err != nil {
			t.Fatalf("%s: %v", tc.expr, err)
		}
		got := sch.Next(base)
		if !got.Equal(tc.want) {
			t.Errorf("%s: got %s want %s", tc.expr, got, tc.want)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	for _, expr := range []string{"", "* * * *", "61 * * * *", "* 24 * * *", "*/0 * * * *", "a * * * *"} {
		if _, err := Parse(expr); err == nil {
			t.Errorf("expected error for %q", expr)
		}
	}
}

func TestTooFrequent(t *testing.T) {
	tooFast := []string{
		"* * * * *",
		"*/2 * * * *",
		"*/4 * * * *",
		"0,3 8 * * *",
		"58,1 * * * *",
		"59,1 23,0 * * *",
	}
	for _, expr := range tooFast {
		sch, err := Parse(expr)
		if err != nil {
			t.Fatalf("parse %q: %v", expr, err)
		}
		if !sch.TooFrequent(5) {
			t.Errorf("expected %q to be rejected as too frequent", expr)
		}
	}
	allowed := []string{
		"*/5 * * * *",
		"*/10 * * * *",
		"0 8 * * 1-5",
		"0,5 8 * * *",
		"59 8 * * *",
		"59,1 23,0 1 1 *",
	}
	for _, expr := range allowed {
		sch, err := Parse(expr)
		if err != nil {
			t.Fatalf("parse %q: %v", expr, err)
		}
		if sch.TooFrequent(5) {
			t.Errorf("expected %q to be allowed at 5m minimum", expr)
		}
	}
}
