package analyze

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/lokielse/gostanbul/internal/profile"
)

func b(sl, sc, el, ec, n int, c int64) profile.Block {
	return profile.Block{StartLine: sl, StartCol: sc, EndLine: el, EndCol: ec, NumStmt: n, Count: c}
}

func mustAnalyze(t *testing.T, src string, blocks ...profile.Block) *File {
	t.Helper()
	f, err := AnalyzeFile("example.com/p/a.go", "p/a.go", []byte(src), blocks)
	if err != nil {
		t.Fatalf("AnalyzeFile: %v", err)
	}
	return f
}

func stateName(s LineState) string {
	return [...]string{"NonCode", "Covered", "Partial", "Uncovered"}[s]
}

// wantStates checks Lines[i].State for every line; want[i] is line i+1.
func wantStates(t *testing.T, f *File, want ...LineState) {
	t.Helper()
	if len(f.Lines) != len(want) {
		t.Fatalf("got %d lines, want %d", len(f.Lines), len(want))
	}
	for i, w := range want {
		if g := f.Lines[i].State; g != w {
			t.Errorf("line %d: state %s, want %s", i+1, stateName(g), stateName(w))
		}
	}
}

func TestPctAndAdd(t *testing.T) {
	if p := (Counter{1962, 2503}).Pct(); math.Abs(p-78.386) > 0.001 {
		t.Errorf("Pct = %v, want ~78.386", p)
	}
	if p := (Counter{0, 0}).Pct(); p != 0 {
		t.Errorf("Pct of empty = %v, want 0", p)
	}
	c := Counter{1, 2}
	c.Add(Counter{3, 4})
	if c != (Counter{4, 6}) {
		t.Errorf("Add = %+v", c)
	}
	m := Metrics{Statements: Counter{1, 2}, Functions: Counter{0, 1}, Lines: Counter{2, 3}}
	m.Add(Metrics{Statements: Counter{1, 1}, Functions: Counter{1, 1}, Lines: Counter{0, 1}})
	want := Metrics{Statements: Counter{2, 3}, Functions: Counter{1, 2}, Lines: Counter{2, 4}}
	if m != want {
		t.Errorf("Metrics.Add = %+v, want %+v", m, want)
	}
}

const getSrc = "package p\n\nfunc Get(fail bool) int {\n\tif fail {\n\t\treturn 0\n\t}\n\treturn 1\n}\n"

// Line numbers in the brief are relative to the function; getSrc has a
// two-line package header, so brief line N is file line N+2.

func TestIfBodyUnexecutedNewStyle(t *testing.T) {
	f := mustAnalyze(t, getSrc, b(4, 2, 4, 9, 1, 1), b(5, 3, 6, 1, 1, 0), b(7, 2, 7, 10, 1, 1))
	wantStates(t, f, NonCode, NonCode, Covered, Covered, Uncovered, NonCode, Covered, NonCode)
	if f.Lines[2].Hits != 1 {
		t.Errorf("signature hits = %d, want 1", f.Lines[2].Hits)
	}
	if f.Metrics.Lines != (Counter{3, 4}) {
		t.Errorf("Lines = %+v, want {3 4}", f.Metrics.Lines)
	}
	if f.Metrics.Statements != (Counter{2, 3}) {
		t.Errorf("Statements = %+v, want {2 3}", f.Metrics.Statements)
	}
}

func TestIfBodyUnexecutedOldStyle(t *testing.T) {
	f := mustAnalyze(t, getSrc, b(4, 2, 4, 10, 1, 1), b(4, 10, 6, 3, 1, 0), b(7, 2, 7, 10, 1, 1))
	wantStates(t, f, NonCode, NonCode, Covered, Covered, Uncovered, NonCode, Covered, NonCode)
	if f.Lines[3].Missed != nil {
		t.Errorf("line 4 Missed = %v, want nil", f.Lines[3].Missed)
	}
}

func TestOneLinePartial(t *testing.T) {
	src := "package p\n\nfunc F(fail bool) int {\n\tif fail { return 1 }\n\treturn 0\n}\n"
	f := mustAnalyze(t, src, b(4, 2, 4, 10, 1, 1), b(4, 12, 4, 21, 1, 0), b(5, 2, 5, 10, 1, 1))
	l := f.Lines[3]
	if l.State != Partial {
		t.Fatalf("line 4 state %s, want Partial", stateName(l.State))
	}
	if !reflect.DeepEqual(l.Missed, []Range{{12, 21}}) {
		t.Errorf("Missed = %v, want [{12 21}]", l.Missed)
	}
	if l.Hits != 1 {
		t.Errorf("Hits = %d, want 1", l.Hits)
	}
}

func TestEmptyFuncCalled(t *testing.T) {
	f := mustAnalyze(t, "package p\n\nfunc Empty() {}\n", b(3, 15, 3, 15, 0, 1))
	if len(f.Funcs) != 1 || !f.Funcs[0].Called || f.Funcs[0].Name != "Empty" || f.Funcs[0].Line != 3 {
		t.Fatalf("Funcs = %+v", f.Funcs)
	}
	if f.Lines[2].State != Covered || f.Lines[2].Hits != 1 {
		t.Errorf("line 3 = %+v, want Covered hits 1", f.Lines[2])
	}
	if f.Metrics.Statements != (Counter{0, 0}) {
		t.Errorf("Statements = %+v", f.Metrics.Statements)
	}
	if f.Metrics.Functions != (Counter{1, 1}) {
		t.Errorf("Functions = %+v", f.Metrics.Functions)
	}
}

func TestNeverCalled(t *testing.T) {
	src := "package p\n\nfunc Never() int {\n\treturn 5\n}\n"
	f := mustAnalyze(t, src, b(4, 2, 5, 1, 1, 0))
	if len(f.Funcs) != 1 || f.Funcs[0].Called {
		t.Fatalf("Funcs = %+v", f.Funcs)
	}
	wantStates(t, f, NonCode, NonCode, Uncovered, Uncovered, NonCode)
	if f.Metrics.Functions != (Counter{0, 1}) {
		t.Errorf("Functions = %+v", f.Metrics.Functions)
	}
}

func TestMethodNames(t *testing.T) {
	src := "package p\n\ntype T struct{}\n\nfunc (t *T) P() {}\n\nfunc (t T) V() {}\n\ntype S[X any] struct{}\n\nfunc (s *S[X]) M() {}\n\nfunc (m M2[K, V]) N() {}\n\ntype M2[K comparable, V any] map[K]V\n\nfunc Decl()\n"
	f := mustAnalyze(t, src)
	var names []string
	for _, fn := range f.Funcs {
		names = append(names, fn.Name)
	}
	want := []string{"(*T).P", "(T).V", "(*S).M", "(M2).N"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
}

func TestClosureAttributedToEnclosing(t *testing.T) {
	src := "package p\n\nvar f = func() int {\n\treturn 1\n}\n\nfunc G() int {\n\th := func() int {\n\t\treturn 2\n\t}\n\treturn h()\n}\n"
	f := mustAnalyze(t, src,
		b(4, 2, 5, 1, 1, 0),
		b(8, 2, 8, 18, 1, 1), b(9, 3, 10, 1, 1, 1), b(11, 2, 11, 12, 1, 1))
	if len(f.Funcs) != 1 || f.Funcs[0].Name != "G" {
		t.Fatalf("Funcs = %+v", f.Funcs)
	}
	if f.Funcs[0].Statements != (Counter{3, 3}) {
		t.Errorf("G Statements = %+v, want {3 3}", f.Funcs[0].Statements)
	}
	if f.Metrics.Statements != (Counter{3, 4}) {
		t.Errorf("file Statements = %+v, want {3 4}", f.Metrics.Statements)
	}
	if f.Lines[3].State != Uncovered {
		t.Errorf("package closure body line state %s, want Uncovered", stateName(f.Lines[3].State))
	}
}

func TestCommentAndBlankLinesInsideBlock(t *testing.T) {
	src := "package p\n\nfunc F() {\n\ta := 1\n\n\t// comment\n\t_ = a /* trailing */\n}\n"
	f := mustAnalyze(t, src, b(4, 2, 7, 7, 2, 1))
	wantStates(t, f, NonCode, NonCode, Covered, Covered, NonCode, NonCode, Covered, NonCode)
}

func TestCRLF(t *testing.T) {
	src := strings.ReplaceAll(getSrc, "\n", "\r\n")
	f := mustAnalyze(t, src, b(4, 2, 4, 9, 1, 1), b(5, 3, 6, 1, 1, 0), b(7, 2, 7, 10, 1, 1))
	wantStates(t, f, NonCode, NonCode, Covered, Covered, Uncovered, NonCode, Covered, NonCode)
}

func TestCRLFRawStringSpanningLines(t *testing.T) {
	src := "package p\r\n\r\nfunc F() string {\r\n\treturn `a\r\n\r\nb`\r\n}\r\n"
	f := mustAnalyze(t, src, b(4, 2, 6, 3, 1, 0))
	// Line 5 is empty inside the raw string; it is part of the literal token.
	wantStates(t, f, NonCode, NonCode, Uncovered, Uncovered, Uncovered, Uncovered, NonCode)
}

func TestBlockOutsideFile(t *testing.T) {
	for _, blk := range []profile.Block{b(99, 1, 99, 2, 1, 1), b(3, 1, 3, 40, 1, 1)} {
		_, err := AnalyzeFile("example.com/p/a.go", "p/a.go", []byte(getSrc), []profile.Block{blk})
		if err == nil || !strings.Contains(err.Error(), "source changed") || !strings.HasPrefix(err.Error(), "p/a.go: ") {
			t.Errorf("block %+v: err = %v, want 'p/a.go: ... source changed'", blk, err)
		}
	}
}

// Fixture verified against Go 1.27.5 (`go test -coverprofile`, mode set,
// test calls Get(false) and Empty()).
const gsxSrc = `package gsx

import "errors"

var pkgClosure = func() int {
	return 1
}

func Get(fail bool) (int, error) {
	if fail {
		return 0, errors.New("x")
	}
	if fail { return 1, nil }
	f := func() int {
		return 2
	}
	switch {
	case fail:
		return 3, nil
	}
	return f(), nil
}

func Empty() {}

func Never() int {
	return 5
}
`

func TestGo127Fixture(t *testing.T) {
	f := mustAnalyze(t, gsxSrc,
		b(6, 2, 7, 1, 1, 0),
		b(10, 2, 10, 10, 1, 1),
		b(11, 3, 12, 1, 1, 0),
		b(13, 2, 13, 10, 1, 1),
		b(13, 12, 13, 27, 1, 0),
		b(14, 2, 14, 18, 1, 1),
		b(15, 3, 16, 1, 1, 1),
		b(17, 2, 17, 9, 1, 1),
		b(19, 3, 19, 16, 1, 0),
		b(21, 2, 21, 17, 1, 1),
		b(24, 15, 24, 15, 0, 1),
		b(27, 2, 28, 1, 1, 0),
	)
	N, C, P, U := NonCode, Covered, Partial, Uncovered
	wantStates(t, f,
		N, N, N, N, N, U, N, N, // 1-8
		C, C, U, N, P, C, C, N, // 9-16
		C, N, U, N, C, N, N, C, // 17-24
		N, U, U, N, // 25-28
	)
	for _, c := range []struct {
		line int
		hits int64
	}{{9, 1}, {11, 0}, {13, 1}, {24, 1}, {26, 0}} {
		if g := f.Lines[c.line-1].Hits; g != c.hits {
			t.Errorf("line %d hits = %d, want %d", c.line, g, c.hits)
		}
	}
	if m := f.Lines[12].Missed; !reflect.DeepEqual(m, []Range{{12, 27}}) {
		t.Errorf("line 13 Missed = %v", m)
	}
	if f.Metrics.Statements != (Counter{6, 11}) {
		t.Errorf("Statements = %+v, want {6 11}", f.Metrics.Statements)
	}
	if f.Metrics.Functions != (Counter{2, 3}) {
		t.Errorf("Functions = %+v, want {2 3}", f.Metrics.Functions)
	}
	if f.Metrics.Lines != (Counter{8, 13}) {
		t.Errorf("Lines = %+v, want {8 13}", f.Metrics.Lines)
	}
	want := []Func{
		{Name: "Get", Line: 9, Called: true, Statements: Counter{6, 9}},
		{Name: "Empty", Line: 24, Called: true, Statements: Counter{0, 0}},
		{Name: "Never", Line: 26, Called: false, Statements: Counter{0, 1}},
	}
	if !reflect.DeepEqual(f.Funcs, want) {
		t.Errorf("Funcs = %+v\nwant %+v", f.Funcs, want)
	}
	if f.Name != "example.com/p/a.go" || f.Rel != "p/a.go" || string(f.Src) != gsxSrc {
		t.Errorf("Name/Rel/Src not preserved")
	}
}

// A //line directive must not remap function positions: profile blocks use
// raw positions of the .go file. Functions after the directive are reported
// by cover under the directive's file name (skipped by the caller), so they
// must yield neither a Func nor a signature line here.
func TestLineDirectiveIgnored(t *testing.T) {
	src := "package gen\n" + //  1
		"\n" + //                        2
		"func Before(n int) int {\n" + // 3
		"\tif n > 0 {\n" + //               4
		"\t\treturn n\n" + //               5
		"\t}\n" + //                        6
		"\treturn -n\n" + //                7
		"}\n" + //                          8
		"\n" + //                           9
		"//line parser.y:1\n" + //          10
		"func Parse(s string) int {\n" + // 11
		"\treturn len(s)\n" + //            12
		"}\n" //                            13
	f := mustAnalyze(t, src, b(3, 24, 4, 11, 1, 1), b(4, 11, 6, 3, 1, 1), b(7, 2, 7, 11, 1, 0))
	if len(f.Funcs) != 1 {
		t.Fatalf("funcs = %+v, want only Before", f.Funcs)
	}
	if fn := f.Funcs[0]; fn.Name != "Before" || fn.Line != 3 || fn.Statements != (Counter{2, 3}) {
		t.Errorf("Before = %+v", fn)
	}
	if f.Metrics.Functions != (Counter{1, 1}) {
		t.Errorf("functions = %+v, want 1/1", f.Metrics.Functions)
	}
	if f.Lines[10].State != NonCode {
		t.Errorf("line 11 (func Parse) state %s, want NonCode", stateName(f.Lines[10].State))
	}
	if f.Lines[0].State != NonCode {
		t.Errorf("line 1 state %s, want NonCode", stateName(f.Lines[0].State))
	}
}
