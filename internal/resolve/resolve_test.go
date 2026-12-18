package resolve

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tempModule(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "go.mod"), "module example.com/m\n\ngo 1.26\n")
	write(t, filepath.Join(dir, "internal/a/a.go"), "package a\n")
	return dir
}

func TestResolveModuleFile(t *testing.T) {
	dir := tempModule(t)
	r, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r.Module() != "example.com/m" {
		t.Fatalf("module = %q", r.Module())
	}
	loc, err := r.Resolve("example.com/m/internal/a/a.go")
	if err != nil {
		t.Fatal(err)
	}
	if loc.Rel != "internal/a/a.go" || loc.External || loc.Abs != filepath.Join(dir, "internal", "a", "a.go") {
		t.Fatalf("loc = %+v", loc)
	}
}

func TestResolveAbsolutePath(t *testing.T) {
	dir := tempModule(t)
	r, _ := New(dir)
	abs := filepath.Join(dir, "internal", "a", "a.go")
	loc, err := r.Resolve(abs)
	if err != nil {
		t.Fatal(err)
	}
	if loc.Rel != "internal/a/a.go" || loc.Abs != abs {
		t.Fatalf("loc = %+v", loc)
	}

	other, _ := filepath.EvalSymlinks(t.TempDir())
	outside := filepath.Join(other, "x", "x.go")
	write(t, outside, "package x\n")
	loc, err = r.Resolve(outside)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(loc.Rel, "_ext/") || loc.Abs != outside {
		t.Fatalf("loc = %+v", loc)
	}
}

func TestResolveMissing(t *testing.T) {
	dir := tempModule(t)
	r, _ := New(dir)
	for _, n := range []string{"example.com/m/nope.go", filepath.Join(dir, "nope.go")} {
		if _, err := r.Resolve(n); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s: err = %v", n, err)
		}
	}
}

func TestResolveExternal(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	write(t, filepath.Join(root, "go.work"), "go 1.26\n\nuse (\n\t./m\n\t./other\n)\n")
	write(t, filepath.Join(root, "m/go.mod"), "module example.com/m\n\ngo 1.26\n")
	write(t, filepath.Join(root, "other/go.mod"), "module example.com/other\n\ngo 1.26\n")
	write(t, filepath.Join(root, "other/b/b.go"), "package b\n")
	r, err := New(filepath.Join(root, "m"))
	if err != nil {
		t.Fatal(err)
	}
	loc, err := r.Resolve("example.com/other/b/b.go")
	if err != nil {
		t.Fatal(err)
	}
	if !loc.External || loc.Rel != "_ext/example.com/other/b/b.go" || loc.Abs != filepath.Join(root, "other", "b", "b.go") {
		t.Fatalf("loc = %+v", loc)
	}
	if _, err := r.Resolve("example.com/other/b/zz.go"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if _, err := r.Resolve("example.com/unknown/q.go"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: err = %v", err)
	}
}

func TestNewWithoutGoMod(t *testing.T) {
	_, err := New(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "go.mod") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveExternalUnknownIncludesStderr(t *testing.T) {
	dir := tempModule(t)
	r, _ := New(dir)
	for i := 0; i < 2; i++ { // second call exercises the cache
		_, err := r.Resolve("example.com/unknown/q.go")
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v", err)
		}
		if !strings.Contains(err.Error(), "go list example.com/unknown:") || !strings.Contains(err.Error(), "example.com/unknown") {
			t.Fatalf("missing go list stderr: %v", err)
		}
		if strings.HasSuffix(err.Error(), ": ") {
			t.Fatalf("empty stderr: %v", err)
		}
	}
}

func TestResolveGoNotStartable(t *testing.T) {
	dir := tempModule(t)
	r, _ := New(dir)
	t.Setenv("PATH", t.TempDir())
	_, err := r.Resolve("example.com/other/b/b.go")
	if err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("want non-NotFound error, got %v", err)
	}
}
