// Package report renders analyzed coverage as HTML pages and summary.json.
package report

import "time"

// GitInfo describes the commit the report was generated from.
type GitInfo struct{ Branch, Commit string }

// Options controls report generation.
type Options struct {
	OutDir      string
	NoSource    bool
	Watermarks  [2]float64 // lo, hi
	Version     string     // e.g. "v0.1.0" or "dev"
	GeneratedAt time.Time
	Git         GitInfo
}
