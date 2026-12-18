package report

import (
	"encoding/json"
	"io"
	"time"

	"github.com/lokielse/gostanbul/internal/analyze"
)

type jsonCounter struct {
	Covered int     `json:"covered"`
	Total   int     `json:"total"`
	Pct     float64 `json:"pct"`
}

type jsonMetrics struct {
	Statements jsonCounter `json:"statements"`
	Functions  jsonCounter `json:"functions"`
	Lines      jsonCounter `json:"lines"`
}

type jsonFile struct {
	Path  string      `json:"path"`
	Total jsonMetrics `json:"total"`
}

type jsonPackage struct {
	Path  string      `json:"path"`
	Total jsonMetrics `json:"total"`
	Files []jsonFile  `json:"files"`
}

type jsonGit struct {
	Branch string `json:"branch"`
	Commit string `json:"commit"`
}

type jsonSummary struct {
	SchemaVersion int           `json:"schemaVersion"`
	Generator     string        `json:"generator"`
	GeneratedAt   string        `json:"generatedAt"`
	Module        string        `json:"module"`
	Mode          string        `json:"mode"`
	Git           *jsonGit      `json:"git,omitempty"`
	Total         jsonMetrics   `json:"total"`
	Skipped       []string      `json:"skipped"`
	Packages      []jsonPackage `json:"packages"`
}

func toCounter(c analyze.Counter) jsonCounter {
	return jsonCounter{Covered: c.Covered, Total: c.Total, Pct: c.Pct()}
}

func toMetrics(m analyze.Metrics) jsonMetrics {
	return jsonMetrics{toCounter(m.Statements), toCounter(m.Functions), toCounter(m.Lines)}
}

// WriteSummary writes summary.json (schema version 1) to w.
func WriteSummary(w io.Writer, r *analyze.Report, opt Options) error {
	s := jsonSummary{
		SchemaVersion: 1,
		Generator:     "gostanbul " + opt.Version,
		GeneratedAt:   opt.GeneratedAt.Format(time.RFC3339),
		Module:        r.Module,
		Mode:          r.Mode,
		Total:         toMetrics(r.Metrics),
		Skipped:       append([]string{}, r.Skipped...),
		Packages:      []jsonPackage{},
	}
	if opt.Git != (GitInfo{}) {
		s.Git = &jsonGit{Branch: opt.Git.Branch, Commit: opt.Git.Commit}
	}
	for _, p := range r.Packages {
		jp := jsonPackage{Path: p.Path, Total: toMetrics(p.Metrics), Files: []jsonFile{}}
		for _, f := range p.Files {
			jp.Files = append(jp.Files, jsonFile{Path: f.Rel, Total: toMetrics(f.Metrics)})
		}
		s.Packages = append(s.Packages, jp)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(s)
}
