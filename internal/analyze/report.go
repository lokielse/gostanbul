package analyze

import (
	"path"
	"sort"
)

// Package groups the files of one directory.
type Package struct {
	Path    string // path.Dir(file.Rel); "." for the module root
	Files   []*File
	Metrics Metrics
}

// Report is the aggregated result for a whole profile.
type Report struct {
	Title, Module, Mode string
	Packages            []*Package // sorted by Path; "." first
	Metrics             Metrics
	Skipped             []string // profile names skipped with a warning, sorted
}

// Build groups files into packages and sums metrics (numerators and
// denominators, never percentages).
func Build(title, module, mode string, files []*File, skipped []string) *Report {
	r := &Report{Title: title, Module: module, Mode: mode}
	byPath := map[string]*Package{}
	for _, f := range files {
		dir := path.Dir(f.Rel)
		p := byPath[dir]
		if p == nil {
			p = &Package{Path: dir}
			byPath[dir] = p
			r.Packages = append(r.Packages, p)
		}
		p.Files = append(p.Files, f)
		p.Metrics.Add(f.Metrics)
		r.Metrics.Add(f.Metrics)
	}
	sort.Slice(r.Packages, func(i, j int) bool {
		a, b := r.Packages[i].Path, r.Packages[j].Path
		if (a == ".") != (b == ".") {
			return a == "."
		}
		return a < b
	})
	for _, p := range r.Packages {
		sort.Slice(p.Files, func(i, j int) bool { return p.Files[i].Rel < p.Files[j].Rel })
	}
	r.Skipped = append([]string(nil), skipped...)
	sort.Strings(r.Skipped)
	return r
}
