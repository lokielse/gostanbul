package report

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/lokielse/gostanbul/internal/analyze"
)

//go:embed templates assets
var embedded embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{
	"pair": func(c cell, label string) labeled { return labeled{c, label} },
}).ParseFS(embedded, "templates/*.tmpl"))

// cell is one metric rendered for display.
type cell struct {
	Pct   string // "78.38%" or "-"
	Frac  string // "1962/2503"
	Level string // watermark class or ""
	Value string // raw percent for sorting; "-1" when there is no data
	Total int
	Width int // bar width in percent
}

type labeled struct {
	C     cell
	Label string
}

type metricCells struct{ Statements, Functions, Lines cell }

type crumb struct{ Name, Href string }

type row struct {
	Name, Href string
	Cells      metricCells
}

type srcLine struct {
	N         int
	Class     string
	Hits      string
	Code      template.HTML
	NotCalled bool
}

type funcRow struct {
	Name   string
	Line   int
	Stmts  cell
	Called bool
}

type page struct {
	Title    string // report title
	Name     string // page name for <title>
	Root     string // relative prefix to the output root
	Crumbs   []crumb
	Current  string
	Summary  metricCells
	Version  string
	Time     string
	Git      string
	Widgets  template.HTML
	Rows     []row
	Lines    []srcLine
	Funcs    []funcRow
	NoSource bool
}

// Write renders the HTML report, assets and summary.json into opt.OutDir.
// Only generated paths are written; nothing in OutDir is deleted.
func Write(r *analyze.Report, opt Options) error {
	if err := checkPaths(r); err != nil {
		return err
	}
	w := writer{r: r, opt: opt}
	if err := w.assets(); err != nil {
		return err
	}
	var sum bytes.Buffer
	if err := WriteSummary(&sum, r, opt); err != nil {
		return err
	}
	if err := w.file("summary.json", sum.Bytes()); err != nil {
		return err
	}
	if err := w.index(); err != nil {
		return err
	}
	for _, p := range r.Packages {
		if p.Path != "." {
			if err := w.pkg(p); err != nil {
				return err
			}
		}
		for _, f := range p.Files {
			if err := w.filePage(f); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkPaths rejects package paths and file Rels that would resolve outside
// OutDir (absolute, "..", or OS-reserved names), before anything is written.
func checkPaths(r *analyze.Report) error {
	local := func(p string) bool {
		return !strings.HasPrefix(p, "/") && filepath.IsLocal(filepath.FromSlash(p))
	}
	for _, p := range r.Packages {
		for _, f := range p.Files {
			if !local(f.Rel) {
				return fmt.Errorf("report: file path %q escapes the output directory", f.Rel)
			}
		}
		if p.Path != "." && !local(p.Path) {
			return fmt.Errorf("report: package path %q escapes the output directory", p.Path)
		}
	}
	return nil
}

type writer struct {
	r   *analyze.Report
	opt Options
}

func (w writer) file(rel string, b []byte) error {
	p := filepath.Join(w.opt.OutDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

func (w writer) assets() error {
	css, err := embedded.ReadFile("assets/gostanbul.css")
	if err != nil {
		return err
	}
	css = append(css, "\n/* chroma */\n"+chromaCSS()...)
	if err := w.file("assets/gostanbul.css", css); err != nil {
		return err
	}
	js, err := embedded.ReadFile("assets/gostanbul.js")
	if err != nil {
		return err
	}
	return w.file("assets/gostanbul.js", js)
}

func (w writer) render(rel, tmpl string, p *page) error {
	p.Title = w.r.Title
	p.Root = strings.Repeat("../", strings.Count(rel, "/"))
	p.Version = w.opt.Version
	p.Time = w.opt.GeneratedAt.Format("2006-01-02 15:04 MST")
	p.Git = gitText(w.opt.Git)
	var b bytes.Buffer
	if err := templates.ExecuteTemplate(&b, tmpl, p); err != nil {
		return fmt.Errorf("render %s: %w", rel, err)
	}
	return w.file(rel, b.Bytes())
}

func gitText(g GitInfo) string {
	c := g.Commit
	if len(c) > 7 {
		c = c[:7]
	}
	switch {
	case g.Branch != "" && c != "":
		return g.Branch + " @ " + c
	case g.Branch != "":
		return g.Branch
	}
	return c
}

func (w writer) cell(c analyze.Counter) cell {
	out := cell{
		Pct:   FormatPct(c),
		Frac:  strconv.Itoa(c.Covered) + "/" + strconv.Itoa(c.Total),
		Level: Level(c, w.opt.Watermarks),
		Value: "-1",
		Total: c.Total,
	}
	if c.Total > 0 {
		out.Pct += "%"
		out.Value = strconv.FormatFloat(c.Pct(), 'f', -1, 64)
		out.Width = c.Covered * 100 / c.Total
	}
	return out
}

func (w writer) cells(m analyze.Metrics) metricCells {
	return metricCells{w.cell(m.Statements), w.cell(m.Functions), w.cell(m.Lines)}
}

func (w writer) index() error {
	var rows []row
	for _, p := range w.r.Packages {
		if p.Path == "." {
			for _, f := range p.Files {
				rows = append(rows, row{Name: f.Rel, Href: f.Rel + ".html", Cells: w.cells(f.Metrics)})
			}
			continue
		}
		rows = append(rows, row{Name: displayPath(p.Path), Href: p.Path + "/index.html", Cells: w.cells(p.Metrics)})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	return w.render("index.html", "index.tmpl", &page{
		Name:    "All files",
		Current: "All files",
		Summary: w.cells(w.r.Metrics),
		Widgets: template.HTML("<!-- widgets -->"),
		Rows:    rows,
	})
}

// displayPath is the label for a package path: external packages (stored under
// _ext/) are listed by their full import path.
func displayPath(p string) string {
	return strings.TrimPrefix(p, "_ext/")
}

func (w writer) pkg(p *analyze.Package) error {
	rel := p.Path + "/index.html"
	pg := &page{
		Name:    displayPath(p.Path),
		Crumbs:  []crumb{{"All files", strings.Repeat("../", strings.Count(rel, "/")) + "index.html"}},
		Current: displayPath(p.Path),
		Summary: w.cells(p.Metrics),
	}
	for _, f := range p.Files {
		base := path.Base(f.Rel)
		pg.Rows = append(pg.Rows, row{Name: base, Href: base + ".html", Cells: w.cells(f.Metrics)})
	}
	sort.SliceStable(pg.Rows, func(i, j int) bool { return pg.Rows[i].Name < pg.Rows[j].Name })
	return w.render(rel, "index.tmpl", pg)
}

var lineClass = map[analyze.LineState]string{
	analyze.NonCode:   "cline-neutral",
	analyze.Covered:   "cline-yes",
	analyze.Partial:   "cline-partial",
	analyze.Uncovered: "cline-no",
}

func (w writer) filePage(f *analyze.File) error {
	rel := f.Rel + ".html"
	dir := path.Dir(f.Rel)
	pg := &page{
		Name:     f.Rel,
		Crumbs:   []crumb{{"All files", strings.Repeat("../", strings.Count(rel, "/")) + "index.html"}},
		Current:  path.Base(f.Rel),
		Summary:  w.cells(f.Metrics),
		NoSource: w.opt.NoSource,
	}
	if dir != "." {
		pg.Crumbs = append(pg.Crumbs, crumb{displayPath(dir), "index.html"})
	}
	if w.opt.NoSource {
		for _, fn := range f.Funcs {
			pg.Funcs = append(pg.Funcs, funcRow{Name: fn.Name, Line: fn.Line, Stmts: w.cell(fn.Statements), Called: fn.Called})
		}
		return w.render(rel, "file.tmpl", pg)
	}
	code, err := highlightLines(f)
	if err != nil {
		code = plainLines(f)
	}
	notCalled := map[int]bool{}
	for _, fn := range f.Funcs {
		if !fn.Called {
			notCalled[fn.Line] = true
		}
	}
	for i, l := range f.Lines {
		sl := srcLine{N: i + 1, Class: lineClass[l.State], NotCalled: notCalled[i+1]}
		if i < len(code) {
			sl.Code = code[i]
		}
		if l.State != analyze.NonCode {
			sl.Hits = strconv.FormatInt(l.Hits, 10) + "x"
		}
		pg.Lines = append(pg.Lines, sl)
	}
	return w.render(rel, "file.tmpl", pg)
}

// plainLines is the fallback when highlighting fails: escaped text per line.
func plainLines(f *analyze.File) []template.HTML {
	src := strings.ReplaceAll(string(f.Src), "\r\n", "\n")
	parts := strings.Split(src, "\n")
	out := make([]template.HTML, len(f.Lines))
	for i := range out {
		if i < len(parts) {
			out[i] = template.HTML(template.HTMLEscapeString(parts[i]))
		}
	}
	return out
}
