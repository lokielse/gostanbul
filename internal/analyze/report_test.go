package analyze

import (
	"reflect"
	"testing"
)

func mf(rel string, sc, st, fc, ft, lc, lt int) *File {
	return &File{Rel: rel, Metrics: Metrics{
		Statements: Counter{sc, st}, Functions: Counter{fc, ft}, Lines: Counter{lc, lt},
	}}
}

func TestBuildGroupsAndSums(t *testing.T) {
	files := []*File{
		mf("internal/b/b.go", 1, 2, 1, 1, 3, 4),
		mf("main.go", 5, 5, 1, 2, 6, 7),
		mf("internal/a/a.go", 2, 3, 0, 1, 1, 2),
		mf("internal/a/z.go", 4, 4, 2, 2, 5, 5),
	}
	r := Build("T", "example.com/m", "set", files, []string{"y", "x"})
	if r.Title != "T" || r.Module != "example.com/m" || r.Mode != "set" {
		t.Fatalf("header = %+v", r)
	}
	var paths []string
	for _, p := range r.Packages {
		paths = append(paths, p.Path)
	}
	if want := []string{".", "internal/a", "internal/b"}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	a := r.Packages[1]
	wantA := Metrics{Statements: Counter{6, 7}, Functions: Counter{2, 3}, Lines: Counter{6, 7}}
	if a.Metrics != wantA {
		t.Errorf("pkg a = %+v, want %+v", a.Metrics, wantA)
	}
	wantTotal := Metrics{Statements: Counter{12, 14}, Functions: Counter{4, 6}, Lines: Counter{15, 18}}
	if r.Metrics != wantTotal {
		t.Errorf("total = %+v, want %+v", r.Metrics, wantTotal)
	}
	if want := []string{"x", "y"}; !reflect.DeepEqual(r.Skipped, want) {
		t.Errorf("skipped = %v, want %v", r.Skipped, want)
	}
}

func TestBuildSortsFiles(t *testing.T) {
	r := Build("T", "m", "set", []*File{mf("p/z.go", 0, 0, 0, 0, 0, 0), mf("p/a.go", 0, 0, 0, 0, 0, 0)}, nil)
	fs := r.Packages[0].Files
	if len(fs) != 2 || fs[0].Rel != "p/a.go" || fs[1].Rel != "p/z.go" {
		t.Fatalf("files = %v", fs)
	}
}
