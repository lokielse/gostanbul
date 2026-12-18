package profile

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func set(mode string, files ...*File) *Set { return &Set{Mode: mode, Files: files} }

func file(name string, blocks ...Block) *File { return &File{Name: name, Blocks: blocks} }

func TestMergeSetSumsMax(t *testing.T) {
	b := func(c int64) *Set { return set("set", file("a.go", Block{10, 2, 12, 1, 2, c})) }
	got, err := Merge(b(0), b(1))
	if err != nil {
		t.Fatal(err)
	}
	if c := got.Files[0].Blocks[0].Count; c != 1 {
		t.Fatalf("count = %d, want 1", c)
	}
}

func TestMergeCountSums(t *testing.T) {
	for _, mode := range []string{"count", "atomic"} {
		a := set(mode, file("a.go", Block{10, 2, 12, 1, 2, 3}))
		b := set(mode, file("a.go", Block{10, 2, 12, 1, 2, 4}))
		got, err := Merge(a, b)
		if err != nil {
			t.Fatal(err)
		}
		if c := got.Files[0].Blocks[0].Count; c != 7 {
			t.Fatalf("%s: count = %d, want 7", mode, c)
		}
	}
}

func TestMergeModeMismatch(t *testing.T) {
	_, err := Merge(set("set"), set("count"))
	if err == nil || !strings.Contains(err.Error(), "mode") {
		t.Fatalf("err = %v, want mode error", err)
	}
}

func TestMergeOverlapIsError(t *testing.T) {
	s := set("set", file("a.go", Block{10, 2, 12, 1, 1, 1}, Block{11, 3, 13, 1, 1, 1}))
	_, err := Merge(s)
	if err == nil || !strings.Contains(err.Error(), "a.go") || !strings.Contains(err.Error(), "source changed") {
		t.Fatalf("err = %v", err)
	}
}

func TestMergeAdjacentNotOverlap(t *testing.T) {
	s := set("set", file("a.go", Block{10, 2, 11, 5, 1, 1}, Block{11, 5, 12, 1, 1, 1}))
	if _, err := Merge(s); err != nil {
		t.Fatal(err)
	}
}

func TestParseFilesZeroWidthBlock(t *testing.T) {
	got, err := ParseFiles([]string{"testdata/p1.out"})
	if err != nil {
		t.Fatal(err)
	}
	want := Block{24, 15, 24, 15, 0, 1}
	for _, b := range got.Files[0].Blocks {
		if b == want {
			return
		}
	}
	t.Fatalf("blocks %v lack %v", got.Files[0].Blocks, want)
}

func TestParseFilesSortsAndMerges(t *testing.T) {
	got, err := ParseFiles([]string{"testdata/p2.out", "testdata/p1.out"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 2 || got.Files[0].Name != "example.com/x/a.go" || got.Files[1].Name != "example.com/x/b.go" {
		t.Fatalf("files = %+v", got.Files)
	}
	a := got.Files[0].Blocks
	if len(a) != 3 || a[0].StartLine != 10 || a[0].Count != 1 || a[1].StartLine != 24 || a[2].StartLine != 30 {
		t.Fatalf("a blocks = %+v", a)
	}
	if got.Files[1].Blocks[0].Count != 1 {
		t.Fatalf("b = %+v", got.Files[1].Blocks)
	}
}

func TestConvertCoverDirs(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}
	mod := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(mod, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/tiny\n\ngo 1.26\n")
	write("main.go", "package main\n\nfunc main() { println(\"hi\") }\n")
	bin := filepath.Join(mod, "bin")
	cmd := exec.Command("go", "build", "-cover", "-o", bin, ".")
	cmd.Dir = mod
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	covdir := filepath.Join(mod, "cov")
	if err := os.Mkdir(covdir, 0o755); err != nil {
		t.Fatal(err)
	}
	run := exec.Command(bin)
	run.Env = append(os.Environ(), "GOCOVERDIR="+covdir)
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	path, err := ConvertCoverDirs([]string{covdir}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseFiles([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) == 0 || len(got.Files[0].Blocks) == 0 {
		t.Fatalf("no blocks: %+v", got)
	}
}
