package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/tools/cover"

	"github.com/lokielse/gostanbul/internal/analyze"
)

// sampleDir copies testdata/sample into a fresh temp dir so go commands run
// outside the gostanbul module, and returns its path.
func sampleDir(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go command not found")
	}
	src, err := filepath.Abs(filepath.Join("..", "..", "testdata", "sample"))
	if err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

// goEnv is the environment for go commands run on the sample module.
func goEnv(extra ...string) []string {
	return append(os.Environ(), append([]string{"GOFLAGS=", "GOWORK=off"}, extra...)...)
}

func goRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = goEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("go %s: %v\n%s%s", strings.Join(args, " "), err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

// runIn runs the CLI with GOFLAGS/GOWORK cleared for go commands it spawns.
func runIn(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOWORK", "off")
	return runCLI(t, dir, args...)
}

type sumCounter struct{ Covered, Total int }

type sumMetrics struct{ Statements, Functions, Lines sumCounter }

type summary struct {
	Total    sumMetrics
	Skipped  []string
	Packages []struct {
		Path  string
		Total sumMetrics
	}
}

func readSummary(t *testing.T, out string) summary {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(out, "summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s summary
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func pct1(c sumCounter) string {
	return fmt.Sprintf("%.1f", analyze.Counter{Covered: c.Covered, Total: c.Total}.Pct())
}

func TestE2EMatchesGoTestCover(t *testing.T) {
	dir := sampleDir(t)
	goOut := goRun(t, dir, "test", "-cover", "-coverprofile=c.out", "./...")
	code, stdout, stderr := runIn(t, dir, "-profile", "c.out", "-o", "out")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if want := "wrote " + filepath.Join("out", "index.html") + " (statements 55.17%)\n"; stdout != want {
		t.Errorf("stdout = %q", stdout)
	}
	s := readSummary(t, filepath.Join(dir, "out"))

	// (a) Totals equal the profile recomputed with x/tools/cover.
	profs, err := cover.ParseProfiles(filepath.Join(dir, "c.out"))
	if err != nil {
		t.Fatal(err)
	}
	var want sumCounter
	for _, p := range profs {
		if !strings.HasSuffix(p.FileName, ".go") {
			continue
		}
		for _, b := range p.Blocks {
			want.Total += b.NumStmt
			if b.Count > 0 {
				want.Covered += b.NumStmt
			}
		}
	}
	if s.Total.Statements != want {
		t.Errorf("total statements %+v, want %+v", s.Total.Statements, want)
	}

	// (b) Per-package percentages equal what go test -cover printed.
	re := regexp.MustCompile(`(?m)^ok\s+(\S+)\s+\S+\s+coverage: ([0-9.]+)% of statements`)
	printed := map[string]string{}
	for _, m := range re.FindAllStringSubmatch(goOut, -1) {
		printed[m[1]] = m[2]
	}
	for imp, rel := range map[string]string{"example.com/sample": ".", "example.com/sample/clean": "clean"} {
		gp, ok := printed[imp]
		if !ok {
			t.Fatalf("go test printed no coverage for %s:\n%s", imp, goOut)
		}
		found := false
		for _, p := range s.Packages {
			if p.Path == rel {
				found = true
				if got := pct1(p.Total.Statements); got != gp {
					t.Errorf("%s: gostanbul %s%%, go test %s%%", imp, got, gp)
				}
			}
		}
		if !found {
			t.Errorf("package %q missing from summary", rel)
		}
	}
}

func TestE2EMatchesCoverFunc(t *testing.T) {
	dir := sampleDir(t)
	goRun(t, dir, "test", "-coverprofile=clean.out", "./clean/")
	funcOut := goRun(t, dir, "tool", "cover", "-func=clean.out")

	var stderr bytes.Buffer
	r, code := run([]string{"-profile", "clean.out", "-o", "out"}, dir, io.Discard, &stderr)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}

	files := map[string]*analyze.File{}
	for _, p := range r.Packages {
		for _, f := range p.Files {
			files[f.Name] = f
		}
	}
	lineRe := regexp.MustCompile(`^(\S+\.go):(\d+):\s+(\S+)\s+([0-9.]+)%$`)
	totalRe := regexp.MustCompile(`^total:\s+\(statements\)\s+([0-9.]+)%$`)
	checked := 0
	for _, line := range strings.Split(strings.TrimSpace(funcOut), "\n") {
		if m := totalRe.FindStringSubmatch(line); m != nil {
			if got := fmt.Sprintf("%.1f", r.Metrics.Statements.Pct()); got != m[1] {
				t.Errorf("total: gostanbul %s%%, cover -func %s%%", got, m[1])
			}
			continue
		}
		m := lineRe.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("unparsed cover -func line %q", line)
			continue
		}
		f := files[m[1]]
		if f == nil {
			t.Errorf("file %s missing from report", m[1])
			continue
		}
		var fn *analyze.Func
		for i := range f.Funcs {
			if fmt.Sprint(f.Funcs[i].Line) == m[2] {
				fn = &f.Funcs[i]
			}
		}
		if fn == nil {
			t.Errorf("%s:%s %s: no function in report", m[1], m[2], m[3])
			continue
		}
		if fn.Statements.Total == 0 {
			continue
		}
		checked++
		if got := fmt.Sprintf("%.1f", fn.Statements.Pct()); got != m[4] {
			t.Errorf("%s:%s %s: gostanbul %s%%, cover -func %s%%", m[1], m[2], m[3], got, m[4])
		}
	}
	if checked == 0 {
		t.Error("no functions compared")
	}
}

func TestE2ESkipsLineDirective(t *testing.T) {
	dir := sampleDir(t)
	goRun(t, dir, "test", "-coverprofile=c.out", "./...")
	code, _, stderr := runIn(t, dir, "-profile", "c.out", "-o", "out")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "warning: skipping") || !strings.Contains(stderr, "parser.y") {
		t.Errorf("stderr = %q", stderr)
	}
	s := readSummary(t, filepath.Join(dir, "out"))
	found := false
	for _, n := range s.Skipped {
		if strings.HasSuffix(n, "parser.y") {
			found = true
		}
	}
	if !found {
		t.Errorf("skipped = %v", s.Skipped)
	}
	// Parse (after the directive) ran but its blocks are under parser.y:
	// it must not appear as a "not called" function of parser.go.
	genFound := false
	for _, p := range s.Packages {
		if p.Path == "gen" {
			genFound = true
			if fn := p.Total.Functions; fn.Total == 0 || fn.Covered != fn.Total {
				t.Errorf("gen functions %+v, want all called", fn)
			}
		}
	}
	if !genFound {
		t.Error("gen package missing from summary")
	}
	page, err := os.ReadFile(filepath.Join(dir, "out", "gen", "parser.go.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "not called") {
		t.Error("gen/parser.go.html has a not called tag")
	}
}

func TestE2EExclude(t *testing.T) {
	dir := sampleDir(t)
	goRun(t, dir, "test", "-coverprofile=c.out", "./...")
	if code, _, stderr := runIn(t, dir, "-profile", "c.out", "-o", "all"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if code, _, stderr := runIn(t, dir, "-profile", "c.out", "-o", "ex", "-exclude", "clean/*"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	all, ex := readSummary(t, filepath.Join(dir, "all")), readSummary(t, filepath.Join(dir, "ex"))
	for _, p := range ex.Packages {
		if p.Path == "clean" {
			t.Error("clean package present despite -exclude")
		}
	}
	if ex.Total.Statements.Total >= all.Total.Statements.Total {
		t.Errorf("excluded total %d not lower than %d", ex.Total.Statements.Total, all.Total.Statements.Total)
	}
}

func TestE2ECoverDir(t *testing.T) {
	dir := sampleDir(t)
	bin := filepath.Join(dir, "sample-bin")
	goRun(t, dir, "build", "-cover", "-o", bin, "./cmd/sample")
	covDir := filepath.Join(dir, "covdata")
	if err := os.Mkdir(covDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "GOCOVERDIR="+covDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("running sample: %v\n%s", err, out)
	}
	code, _, stderr := runIn(t, dir, "-coverdir", "covdata", "-o", "out")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "index.html")); err != nil {
		t.Fatal(err)
	}
	if s := readSummary(t, filepath.Join(dir, "out")); s.Total.Statements.Covered == 0 {
		t.Errorf("no covered statements: %+v", s.Total)
	}
}

func TestE2EPartialLineRendered(t *testing.T) {
	dir := sampleDir(t)
	goRun(t, dir, "test", "-coverprofile=c.out", "./...")
	if code, _, stderr := runIn(t, dir, "-profile", "c.out", "-o", "out"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	data, err := os.ReadFile(filepath.Join(dir, "out", "sample.go.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	for _, want := range []string{"cline-partial", "cstat-no"} {
		if !strings.Contains(page, want) {
			t.Errorf("sample.go.html lacks %q", want)
		}
	}
	var never string
	for _, l := range strings.Split(page, "\n") {
		if strings.Contains(l, `id="L37"`) {
			never = l
		}
	}
	if !strings.Contains(never, "Never") || !strings.Contains(never, "not called") {
		t.Errorf("Never signature line = %q", never)
	}
}

func TestE2EMergeTwoProfiles(t *testing.T) {
	dir := sampleDir(t)
	goRun(t, dir, "test", "-coverprofile=a.out", ".")
	goRun(t, dir, "test", "-coverprofile=b.out", "./clean/")
	code, _, stderr := runIn(t, dir, "-profile", "a.out", "-profile", "b.out", "-o", "out")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	// Recompute the statement counters by merging both profiles (set mode).
	type blk struct {
		file                    string
		sl, sc, el, ec, numStmt int
	}
	seen := map[blk]bool{}
	var covered, total int
	for _, name := range []string{"a.out", "b.out"} {
		ps, err := cover.ParseProfiles(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range ps {
			for _, b := range p.Blocks {
				k := blk{p.FileName, b.StartLine, b.StartCol, b.EndLine, b.EndCol, b.NumStmt}
				if !seen[k] {
					seen[k] = true
					total += b.NumStmt
				}
			}
		}
	}
	hit := map[blk]bool{}
	for _, name := range []string{"a.out", "b.out"} {
		ps, _ := cover.ParseProfiles(filepath.Join(dir, name))
		for _, p := range ps {
			for _, b := range p.Blocks {
				if b.Count > 0 {
					hit[blk{p.FileName, b.StartLine, b.StartCol, b.EndLine, b.EndCol, b.NumStmt}] = true
				}
			}
		}
	}
	for k := range hit {
		covered += k.numStmt
	}
	s := readSummary(t, filepath.Join(dir, "out"))
	if got := s.Total.Statements; got.Covered != covered || got.Total != total {
		t.Errorf("statements %+v, want covered %d total %d", got, covered, total)
	}
	paths := map[string]bool{}
	for _, p := range s.Packages {
		paths[p.Path] = true
	}
	if !paths["clean"] || !paths["."] && !hasRootFile(t, dir) {
		t.Errorf("packages = %v, want both root and clean", paths)
	}
}

func hasRootFile(t *testing.T, dir string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(dir, "out", "main.go.html"))
	return err == nil
}
