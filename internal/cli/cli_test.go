package cli

import (
	"bytes"
	"strings"
	"testing"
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
