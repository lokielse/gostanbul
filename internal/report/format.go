package report

import (
	"strconv"
	"strings"

	"github.com/lokielse/gostanbul/internal/analyze"
)

// FormatPct renders a counter as a percentage truncated to 2 decimals with
// trailing zeros trimmed; "-" when the denominator is 0.
func FormatPct(c analyze.Counter) string {
	if c.Total == 0 {
		return "-"
	}
	h := int64(c.Covered) * 10000 / int64(c.Total) // hundredths of a percent
	s := strconv.FormatInt(h/100, 10)
	if frac := h % 100; frac != 0 {
		f := ""
		if frac < 10 {
			f = "0"
		}
		s += "." + strings.TrimRight(f+strconv.FormatInt(frac, 10), "0")
	}
	return s
}

// Level returns the watermark class for c: "" (no data), "low", "medium" or "high".
func Level(c analyze.Counter, wm [2]float64) string {
	if c.Total == 0 {
		return ""
	}
	p := c.Pct()
	switch {
	case p < wm[0]:
		return "low"
	case p < wm[1]:
		return "medium"
	}
	return "high"
}
