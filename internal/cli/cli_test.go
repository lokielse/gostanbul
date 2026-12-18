package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lokielse/gostanbul/internal/resolve"
)

func runCLI(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = Run(args, dir, &out, &errb)
	return code, out.String(), errb.String()
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"-watermarks", "80,50"},
		{"-watermarks", "50"},
		{"-watermarks", "-1,50"},
		{"-watermarks", "50,101"},
		{"-watermarks", "a,b"},
		{"-exclude", "["},
		{"-nope"},
		{"stray"},
	} {
		code, _, stderr := runCLI(t, t.TempDir(), args...)
		if code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
		if stderr == "" {
			t.Errorf("%v: empty stderr", args)
		}
	}
}

func TestMissingProfile(t *testing.T) {
	dir := t.TempDir()
	code, _, stderr := runCLI(t, dir, "-profile", "nope.out")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !strings.Contains(stderr, "nope.out") {
		t.Errorf("stderr %q does not name the profile", stderr)
	}
	// Default profile is coverage.out.
	code, _, stderr = runCLI(t, dir)
	if code != 1 || !strings.Contains(stderr, "coverage.out") {
		t.Errorf("default: exit %d, stderr %q", code, stderr)
	}
}

func TestDetectGitEnv(t *testing.T) {
	env := map[string]string{
		"GITHUB_HEAD_REF": "feature/x",
		"GITHUB_REF_NAME": "42/merge",
		"GITHUB_SHA":      "0123456789abcdef",
	}
	g := detectGit(t.TempDir(), func(k string) string { return env[k] })
	if g.Branch != "feature/x" || g.Commit != "0123456789abcdef" {
		t.Errorf("got %+v", g)
	}
	delete(env, "GITHUB_HEAD_REF")
	g = detectGit(t.TempDir(), func(k string) string { return env[k] })
	if g.Branch != "42/merge" {
		t.Errorf("got %+v", g)
	}
}

func TestDetectGitNoRepo(t *testing.T) {
	g := detectGit(t.TempDir(), func(string) string { return "" })
	if g.Branch != "" || g.Commit != "" {
		t.Errorf("expected empty, got %+v", g)
	}
}

func TestVersionFlag(t *testing.T) {
	code, stdout, _ := runCLI(t, t.TempDir(), "-version")
	if code != 0 || strings.TrimSpace(stdout) != "gostanbul dev" {
		t.Errorf("exit %d, stdout %q", code, stdout)
	}
}

func TestMatchExclude(t *testing.T) {
	for _, c := range []struct {
		pattern, rel string
		want         bool
	}{
		{"*.pb.go", "x.pb.go", true},
		{"*.pb.go", "api/v1/x.pb.go", true},
		{"zz_generated*.go", "pkg/a/zz_generated.deepcopy.go", true},
		{"internal/mocks", "internal/mocks/a/b.go", true},
		{"internal/mocks", "internal/mocks/b.go", true},
		{"internal/*/testutil", "internal/db/testutil/x.go", true},
		{"internal/*/testutil", "internal/db/x.go", false},
		{"clean/*", "clean/a.go", true},
		{"internal/gen/*.go", "other/internal/gen/a.go", false},
		{"*.pb.go", "api/x.go", false},
		{"internal/mocks", "internal/mocksx/a.go", false},
		{"mocks", "internal/mocks/a.go", false},
	} {
		if got := matchExclude(c.pattern, c.rel); got != c.want {
			t.Errorf("matchExclude(%q, %q) = %v, want %v", c.pattern, c.rel, got, c.want)
		}
	}
}

func TestSkipReason(t *testing.T) {
	err := fmt.Errorf("%s: %w: go list example.com/x: %s", "example.com/x/a.go", resolve.ErrNotFound, "line one\nline two\n")
	got := skipReason("example.com/x/a.go", err)
	if got != "source file not found: go list example.com/x: line one" {
		t.Errorf("reason = %q", got)
	}
}

func TestUnusedExcludeWarns(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/x\n\ngo 1.26\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "a.go"), []byte("package x\n\nfunc F() {}\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "c.out"), []byte("mode: set\nexample.com/x/a.go:3.10,3.12 0 1\n"), 0o644)
	code, _, stderr := runCLI(t, dir, "-profile", "c.out", "-o", "out", "-exclude", "nomatch/*", "-exclude", "*.go")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, `warning: -exclude pattern "nomatch/*" matched no files`) {
		t.Errorf("stderr = %q", stderr)
	}
	if strings.Contains(stderr, `"*.go"`) {
		t.Errorf("used pattern warned: %q", stderr)
	}
}
