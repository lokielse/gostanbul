// Package cli implements the gostanbul command line.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/lokielse/gostanbul/internal/analyze"
	"github.com/lokielse/gostanbul/internal/profile"
	"github.com/lokielse/gostanbul/internal/report"
	"github.com/lokielse/gostanbul/internal/resolve"
)

// Version is the gostanbul version, set with -ldflags "-X ...cli.Version=v1.2.3".
// When it is "dev", Run falls back to the module version from the build info.
var Version = "dev"

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

// multiFlag is a repeatable string flag.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

type config struct {
	profiles, coverDirs, excludes multiFlag
	out, title                    string
	noSource, version             bool
	watermarks                    [2]float64
}

// Run executes gostanbul with args (without the program name) in the working
// directory dir and returns the process exit code: 0 on success, 1 on runtime
// errors, 2 on usage errors. Low coverage is never an error.
func Run(args []string, dir string, stdout, stderr io.Writer) int {
	_, code := run(args, dir, stdout, stderr)
	return code
}

// run is Run that also returns the built report (nil unless code is 0 and a
// report was generated).
func run(args []string, dir string, stdout, stderr io.Writer) (*analyze.Report, int) {
	cfg, code, ok := parseFlags(args, stderr)
	if !ok {
		return nil, code
	}
	if cfg.version {
		fmt.Fprintf(stdout, "gostanbul %s\n", version())
		return nil, exitOK
	}
	r, outDir, err := generate(cfg, dir, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "gostanbul: %v\n", err)
		return nil, exitError
	}
	pct := report.FormatPct(r.Metrics.Statements)
	if pct != "-" {
		pct += "%"
	}
	fmt.Fprintf(stdout, "wrote %s (statements %s)\n", filepath.Join(outDir, "index.html"), pct)
	return r, exitOK
}

// parseFlags parses and validates args. ok is false when the caller should
// exit with code.
func parseFlags(args []string, stderr io.Writer) (cfg config, code int, ok bool) {
	fs := flag.NewFlagSet("gostanbul", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Var(&cfg.profiles, "profile", "coverprofile to read; repeatable (default: coverage.out)")
	fs.Var(&cfg.coverDirs, "coverdir", "read a GOCOVERDIR instead (via `go tool covdata textfmt`); repeatable")
	fs.StringVar(&cfg.out, "o", "coverage", "output directory")
	fs.StringVar(&cfg.title, "title", "", "report title (default: module path)")
	fs.BoolVar(&cfg.noSource, "no-source", false, "omit source code from the report")
	wm := fs.String("watermarks", "50,80", "coloring thresholds `lo,hi` in percent")
	fs.Var(&cfg.excludes, "exclude", "exclude files by module-relative path `glob`; repeatable")
	fs.BoolVar(&cfg.version, "version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return cfg, exitOK, false
		}
		return cfg, exitUsage, false
	}
	usage := func(format string, a ...any) (config, int, bool) {
		fmt.Fprintf(stderr, "gostanbul: "+format+"\n", a...)
		fs.Usage()
		return cfg, exitUsage, false
	}
	if fs.NArg() > 0 {
		return usage("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	w, err := parseWatermarks(*wm)
	if err != nil {
		return usage("invalid -watermarks %q: %v", *wm, err)
	}
	cfg.watermarks = w
	for _, p := range cfg.excludes {
		if _, err := path.Match(p, ""); err != nil {
			return usage("invalid -exclude pattern %q: %v", p, err)
		}
	}
	if len(cfg.profiles) == 0 && len(cfg.coverDirs) == 0 {
		cfg.profiles = multiFlag{"coverage.out"}
	}
	return cfg, exitOK, true
}

func parseWatermarks(s string) ([2]float64, error) {
	var w [2]float64
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return w, errors.New("want lo,hi")
	}
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return w, fmt.Errorf("%q is not a number", p)
		}
		w[i] = v
	}
	if !(0 <= w[0] && w[0] < w[1] && w[1] <= 100) {
		return w, errors.New("want 0 <= lo < hi <= 100")
	}
	return w, nil
}

// generate runs the pipeline and returns the report and the output directory
// as given by the user (for display).
func generate(cfg config, dir string, stderr io.Writer) (*analyze.Report, string, error) {
	abs := func(p string) string {
		if filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(dir, p)
	}

	var paths []string
	for _, p := range cfg.profiles {
		paths = append(paths, abs(p))
	}
	if len(cfg.coverDirs) > 0 {
		tmp, err := os.MkdirTemp("", "gostanbul-")
		if err != nil {
			return nil, "", err
		}
		defer os.RemoveAll(tmp)
		var dirs []string
		for _, d := range cfg.coverDirs {
			dirs = append(dirs, abs(d))
		}
		p, err := profile.ConvertCoverDirs(dirs, tmp)
		if err != nil {
			return nil, "", err
		}
		paths = append(paths, p)
	}
	set, err := profile.ParseFiles(paths)
	if err != nil {
		return nil, "", err
	}

	res, err := resolve.New(dir)
	if err != nil {
		return nil, "", err
	}

	var files []*analyze.File
	var skipped []string
	skip := func(name, reason string) {
		fmt.Fprintf(stderr, "warning: skipping %s: %s\n", name, reason)
		skipped = append(skipped, name)
	}
	usedExcl := make([]bool, len(cfg.excludes))
	for _, pf := range set.Files {
		if !strings.HasSuffix(pf.Name, ".go") {
			skip(pf.Name, "not a .go file (//line directive?)")
			continue
		}
		loc, err := res.Resolve(pf.Name)
		if errors.Is(err, resolve.ErrNotFound) {
			skip(pf.Name, skipReason(pf.Name, err))
			continue
		}
		if err != nil {
			return nil, "", err
		}
		if i := excludedBy(cfg.excludes, loc.Rel); i >= 0 {
			usedExcl[i] = true
			continue
		}
		src, err := os.ReadFile(loc.Abs)
		if err != nil {
			return nil, "", err
		}
		f, err := analyze.AnalyzeFile(pf.Name, loc.Rel, src, pf.Blocks)
		if err != nil {
			return nil, "", err
		}
		files = append(files, f)
	}

	for i, p := range cfg.excludes {
		if !usedExcl[i] {
			fmt.Fprintf(stderr, "warning: -exclude pattern %q matched no files\n", p)
		}
	}

	title := cfg.title
	if title == "" {
		title = res.Module()
	}
	r := analyze.Build(title, res.Module(), set.Mode, files, skipped)
	opt := report.Options{
		OutDir:      abs(cfg.out),
		NoSource:    cfg.noSource,
		Watermarks:  cfg.watermarks,
		Version:     version(),
		GeneratedAt: time.Now(),
		Git:         detectGit(dir, os.Getenv),
	}
	if err := report.Write(r, opt); err != nil {
		return nil, "", err
	}
	return r, cfg.out, nil
}

// skipReason turns a resolve error into a short reason: it drops the leading
// "<name>: " (the warning already names the file) and keeps only the first line
// of any go list stderr.
func skipReason(name string, err error) string {
	msg := strings.TrimPrefix(err.Error(), name+": ")
	msg, _, _ = strings.Cut(msg, "\n")
	return strings.TrimSpace(msg)
}

// matchExclude reports whether pattern excludes the module-relative path rel.
// The pattern is a path.Match glob against rel; without a "/" it is also
// matched against the base name; and it excludes everything under a directory
// it matches.
func matchExclude(pattern, rel string) bool {
	if ok, _ := path.Match(pattern, rel); ok {
		return true
	}
	if !strings.Contains(pattern, "/") {
		if ok, _ := path.Match(pattern, path.Base(rel)); ok {
			return true
		}
	}
	for dir := path.Dir(rel); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if ok, _ := path.Match(pattern, dir); ok {
			return true
		}
	}
	return false
}

// excludedBy returns the index of the first pattern excluding rel, or -1.
func excludedBy(patterns []string, rel string) int {
	for i, p := range patterns {
		if matchExclude(p, rel) {
			return i
		}
	}
	return -1
}

func version() string {
	if Version != "dev" {
		return Version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return Version
}
