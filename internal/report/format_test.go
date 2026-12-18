package report

import (
	"testing"

	"github.com/lokielse/gostanbul/internal/analyze"
)

func TestFormatPct(t *testing.T) {
	cases := []struct {
		c    analyze.Counter
		want string
	}{
		{analyze.Counter{Covered: 1962, Total: 2503}, "78.38"},
		{analyze.Counter{Covered: 12, Total: 13}, "92.3"},
		{analyze.Counter{Covered: 5, Total: 5}, "100"},
		{analyze.Counter{Covered: 99999, Total: 100000}, "99.99"},
		{analyze.Counter{Covered: 0, Total: 10}, "0"},
		{analyze.Counter{Covered: 0, Total: 0}, "-"},
	}
	for _, tc := range cases {
		if got := FormatPct(tc.c); got != tc.want {
			t.Errorf("FormatPct(%+v) = %q, want %q", tc.c, got, tc.want)
		}
	}
}

func TestLevel(t *testing.T) {
	wm := [2]float64{50, 80}
	cases := []struct {
		c    analyze.Counter
		want string
	}{
		{analyze.Counter{Covered: 4999, Total: 10000}, "low"},
		{analyze.Counter{Covered: 5000, Total: 10000}, "medium"},
		{analyze.Counter{Covered: 7999, Total: 10000}, "medium"},
		{analyze.Counter{Covered: 8000, Total: 10000}, "high"},
		{analyze.Counter{}, ""},
	}
	for _, tc := range cases {
		if got := Level(tc.c, wm); got != tc.want {
			t.Errorf("Level(%+v) = %q, want %q", tc.c, got, tc.want)
		}
	}
}
