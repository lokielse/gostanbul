package report

import (
	"bytes"
	"flag"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/lokielse/gostanbul/internal/analyze"
)

var update = flag.Bool("update", false, "rewrite golden files")

const dbSrc = `package store

import "fmt"

// Get reads one item.
func Get(id int) (string, error) {
	if id < 0 {
		return "", fmt.Errorf("bad id %d", id)
	}
	if id == 0 { return "zero <&>", nil }
	return "item", nil
}

func Migrate() error {
	return nil
}
`

// distinctive source text that must never appear with NoSource.
const dbSecret = `bad id %d`

func m(sc, st, fc, ft, lc, lt int) analyze.Metrics {
	return analyze.Metrics{
		Statements: analyze.Counter{Covered: sc, Total: st},
		Functions:  analyze.Counter{Covered: fc, Total: ft},
		Lines:      analyze.Counter{Covered: lc, Total: lt},
	}
}

func dbFile() *analyze.File {
	lines := make([]analyze.Line, strings.Count(dbSrc, "\n")+1)
	cov := func(n int) { lines[n-1] = analyze.Line{State: analyze.Covered, Hits: 3} }
	unc := func(n int) { lines[n-1] = analyze.Line{State: analyze.Uncovered} }
	cov(6)
	cov(7)
	unc(8)
	l10 := strings.Split(dbSrc, "\n")[9]
	start := strings.Index(l10, "return") + 1
	end := strings.Index(l10, " }") + 1
	lines[9] = analyze.Line{State: analyze.Partial, Hits: 3, Missed: []analyze.Range{{Start: start, End: end}}}
	cov(11)
	unc(14)
	unc(15)
	return &analyze.File{
		Name: "github.com/x/proj/internal/store/db.go", Rel: "internal/store/db.go",
		Src: []byte(dbSrc), Lines: lines,
		Funcs: []analyze.Func{
			{Name: "Get", Line: 6, Called: true, Statements: analyze.Counter{Covered: 4, Total: 5}},
			{Name: "Migrate", Line: 14, Called: false, Statements: analyze.Counter{Covered: 0, Total: 1}},
		},
		Metrics: m(4, 6, 1, 2, 4, 7),
	}
}

func simpleFile(rel string, met analyze.Metrics) *analyze.File {
	src := "package p\n\nfunc F() {}\n"
	return &analyze.File{
		Name: "github.com/x/proj/" + rel, Rel: rel, Src: []byte(src),
		Lines:   []analyze.Line{{}, {}, {State: analyze.Covered, Hits: 1}, {}},
		Funcs:   []analyze.Func{{Name: "F", Line: 3, Called: true, Statements: analyze.Counter{Covered: 1, Total: 1}}},
		Metrics: met,
	}
}

func goldenReport() *analyze.Report {
	mainGo := simpleFile("main.go", m(5, 5, 1, 1, 4, 4))
	server := simpleFile("cmd/server/main.go", m(28, 34, 3, 4, 22, 27))
	cache := simpleFile("internal/store/cache.go", m(1, 10, 0, 2, 1, 8))
	db := dbFile()
	pk := func(p string, fs ...*analyze.File) *analyze.Package {
		pkg := &analyze.Package{Path: p, Files: fs}
		for _, f := range fs {
			pkg.Metrics.Add(f.Metrics)
		}
		return pkg
	}
	r := &analyze.Report{
		Title: "github.com/x/proj", Module: "github.com/x/proj", Mode: "set",
		Packages: []*analyze.Package{pk(".", mainGo), pk("cmd/server", server), pk("internal/store", cache, db)},
	}
	for _, p := range r.Packages {
		r.Metrics.Add(p.Metrics)
	}
	return r
}

func goldenOpts(dir string) Options {
	return Options{
		OutDir:      dir,
		Watermarks:  [2]float64{50, 80},
		Version:     "test",
		GeneratedAt: time.Date(2026, 12, 17, 18, 2, 0, 0, time.UTC),
		Git:         GitInfo{Branch: "main", Commit: "a1b2c3d4"},
	}
}

func writeTo(t *testing.T, r *analyze.Report, opt Options) string {
	t.Helper()
	if err := Write(r, opt); err != nil {
		t.Fatal(err)
	}
	return opt.OutDir
}

func checkGolden(t *testing.T, got []byte, name string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from golden (run with -update to regenerate)\n--- got ---\n%s", name, got)
	}
}

func read(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// allFiles returns every regular file under dir, keyed by slash path.
func allFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestWriteGolden(t *testing.T) {
	dir := writeTo(t, goldenReport(), goldenOpts(t.TempDir()))
	checkGolden(t, []byte(read(t, dir, "index.html")), "index.html")
	checkGolden(t, []byte(read(t, dir, "internal/store/index.html")), "pkg.html")
	checkGolden(t, []byte(read(t, dir, "internal/store/db.go.html")), "file.html")

	files := allFiles(t, dir)
	for _, want := range []string{
		"index.html", "main.go.html", "cmd/server/index.html", "cmd/server/main.go.html",
		"internal/store/index.html", "internal/store/db.go.html", "internal/store/cache.go.html",
		"assets/gostanbul.css", "assets/gostanbul.js", "summary.json",
	} {
		if _, ok := files[want]; !ok {
			t.Errorf("missing %s", want)
		}
	}
	if len(files) != 10 {
		t.Errorf("wrote %d files, want 10: %v", len(files), keys(files))
	}
	if _, ok := files["index.html"]; ok && strings.Contains(files["index.html"], `href="./index.html"`) {
		t.Error("root package must not get its own page link")
	}
	if !strings.Contains(files["assets/gostanbul.css"], ".chroma .k") {
		t.Error("chroma CSS not appended to stylesheet")
	}
	if !strings.Contains(files["summary.json"], `"schemaVersion": 1`) {
		t.Error("summary.json not written")
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestWriteNoSource(t *testing.T) {
	opt := goldenOpts(t.TempDir())
	opt.NoSource = true
	dir := writeTo(t, goldenReport(), opt)
	checkGolden(t, []byte(read(t, dir, "internal/store/db.go.html")), "file-nosource.html")
	for name, content := range allFiles(t, dir) {
		for _, s := range []string{dbSecret, "package store", "package p", "fmt.Errorf"} {
			if strings.Contains(content, s) {
				t.Errorf("%s contains source text %q", name, s)
			}
		}
	}
	page := read(t, dir, "internal/store/db.go.html")
	if !strings.Contains(page, "Migrate") || !strings.Contains(page, "not called") {
		t.Errorf("function table missing:\n%s", page)
	}
}

func TestWriteOffline(t *testing.T) {
	dir := writeTo(t, goldenReport(), goldenOpts(t.TempDir()))
	ref := regexp.MustCompile(`<(?:script src|link [^>]*href)="([^"]*)"`)
	for name, content := range allFiles(t, dir) {
		if strings.Contains(content, "http://") || strings.Contains(content, "https://") {
			t.Errorf("%s contains an absolute URL", name)
		}
		for _, mm := range ref.FindAllStringSubmatch(content, -1) {
			u := strings.TrimLeft(mm[1], "./")
			if !strings.HasPrefix(u, "assets/") {
				t.Errorf("%s references %q outside assets/", name, mm[1])
			}
		}
	}
}

func TestWritePreservesForeignFiles(t *testing.T) {
	dir := t.TempDir()
	foreign := map[string]string{
		".git/HEAD":    "ref: refs/heads/gh-pages\n",
		"CNAME":        "cov.example.org\n",
		"old/keep.txt": "keep me",
	}
	for rel, content := range foreign {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeTo(t, goldenReport(), goldenOpts(dir))
	writeTo(t, goldenReport(), goldenOpts(dir)) // regeneration
	for rel, content := range foreign {
		if got := read(t, dir, rel); got != content {
			t.Errorf("%s = %q, want %q", rel, got, content)
		}
	}
}

func TestWriteEscapes(t *testing.T) {
	f := simpleFile("a/<x>.go", m(1, 2, 0, 0, 1, 2))
	r := &analyze.Report{
		Title: "<b>x</b>", Module: "m", Mode: "set",
		Packages: []*analyze.Package{{Path: "a", Files: []*analyze.File{f}, Metrics: f.Metrics}},
		Metrics:  f.Metrics,
	}
	dir := writeTo(t, r, goldenOpts(t.TempDir()))
	files := allFiles(t, dir)
	if _, ok := files["a/<x>.go.html"]; !ok {
		t.Fatalf("file page missing: %v", keys(files))
	}
	for name, content := range files {
		if strings.Contains(content, "NaN") {
			t.Errorf("%s contains NaN", name)
		}
		if strings.HasSuffix(name, ".html") {
			if strings.Contains(content, "<b>x</b>") || strings.Contains(content, "<x>") {
				t.Errorf("%s contains unescaped text", name)
			}
			if !strings.Contains(content, "&lt;b&gt;x&lt;/b&gt;") {
				t.Errorf("%s lacks escaped title", name)
			}
		}
	}
	pkg := files["a/index.html"]
	if !strings.Contains(pkg, "&lt;x&gt;.go") {
		t.Errorf("escaped file name missing:\n%s", pkg)
	}
	// Functions {0,0}: "-" cells with no level class.
	cell := regexp.MustCompile(`<td class="([^"]*)"[^>]*>-</td>`)
	cells := cell.FindAllStringSubmatch(pkg, -1)
	if len(cells) != 2 {
		t.Fatalf("want 2 '-' cells (pct, abs), got %d:\n%s", len(cells), pkg)
	}
	for _, c := range cells {
		if regexp.MustCompile(`\b(low|medium|high)\b`).MatchString(c[1]) {
			t.Errorf("'-' cell has level class %q", c[1])
		}
	}
	if !strings.Contains(files["a/<x>.go.html"], "<b>-</b> Functions") {
		t.Errorf("file summary should show '-' for functions")
	}
}

func TestWriteRelativeLinks(t *testing.T) {
	dir := writeTo(t, goldenReport(), goldenOpts(t.TempDir()))
	page := read(t, dir, "internal/store/db.go.html")
	for _, want := range []string{
		`<link rel="stylesheet" href="../../assets/gostanbul.css">`,
		`<script src="../../assets/gostanbul.js"></script>`,
		`<a href="../../index.html">All files</a>`,
		`<a href="index.html">internal/store</a>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s", want)
		}
	}
	root := read(t, dir, "main.go.html")
	if !strings.Contains(root, `href="assets/gostanbul.css"`) || !strings.Contains(root, `<a href="index.html">All files</a>`) {
		t.Errorf("root file page links wrong")
	}
	index := read(t, dir, "index.html")
	for _, want := range []string{`href="cmd/server/index.html"`, `href="internal/store/index.html"`, `href="main.go.html"`} {
		if !strings.Contains(index, want) {
			t.Errorf("index missing %s", want)
		}
	}
	if !strings.Contains(index, "<!-- widgets -->") {
		t.Error("index lacks widgets slot")
	}
}

func TestWriteRejectsEscapingPath(t *testing.T) {
	for _, rel := range []string{"../evil.go", "/etc/x.go", "a/../../evil.go"} {
		t.Run(rel, func(t *testing.T) {
			parent := t.TempDir()
			out := filepath.Join(parent, "out", "cov")
			f := simpleFile(rel, m(1, 1, 1, 1, 1, 1))
			r := &analyze.Report{
				Title: "t", Module: "m", Mode: "set",
				Packages: []*analyze.Package{{Path: path.Dir(rel), Files: []*analyze.File{f}, Metrics: f.Metrics}},
				Metrics:  f.Metrics,
			}
			err := Write(r, goldenOpts(out))
			if err == nil || !strings.Contains(err.Error(), rel) {
				t.Fatalf("err = %v, want error naming %q", err, rel)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("output dir created despite error: %v", err)
			}
			if got := allFiles(t, parent); len(got) != 0 {
				t.Errorf("files written: %v", keys(got))
			}
		})
	}
}

func TestWriteExtLabels(t *testing.T) {
	f := simpleFile("_ext/example.com/o/b/b.go", m(1, 2, 0, 0, 1, 2))
	r := &analyze.Report{
		Title: "t", Module: "m", Mode: "set",
		Packages: []*analyze.Package{{Path: "_ext/example.com/o/b", Files: []*analyze.File{f}, Metrics: f.Metrics}},
		Metrics:  f.Metrics,
	}
	files := allFiles(t, writeTo(t, r, goldenOpts(t.TempDir())))
	idx := files["index.html"]
	if !strings.Contains(idx, ">example.com/o/b<") || strings.Contains(idx, ">_ext/example.com/o/b<") {
		t.Errorf("index label wrong:\n%s", idx)
	}
	if !strings.Contains(idx, `href="_ext/example.com/o/b/index.html"`) {
		t.Errorf("index href changed:\n%s", idx)
	}
	pkg := files["_ext/example.com/o/b/index.html"]
	if !strings.Contains(pkg, "All files</a> example.com/o/b") || strings.Contains(pkg, "_ext/example.com/o/b</h1>") {
		t.Errorf("package page label wrong:\n%s", pkg)
	}
	file := files["_ext/example.com/o/b/b.go.html"]
	if !strings.Contains(file, ">example.com/o/b<") || strings.Contains(file, ">_ext/example.com/o/b<") {
		t.Errorf("file page breadcrumb wrong:\n%s", file)
	}
}
