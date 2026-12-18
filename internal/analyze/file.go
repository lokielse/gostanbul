package analyze

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"math"
	"slices"
	"sort"

	"github.com/lokielse/gostanbul/internal/profile"
)

// LineState is the coverage state of one source line.
type LineState uint8

const (
	NonCode LineState = iota
	Covered
	Partial
	Uncovered
)

// Range is a span of 1-based byte columns on one line, End exclusive.
type Range struct{ Start, End int }

// Line is the coverage of one source line.
type Line struct {
	State  LineState
	Hits   int64
	Missed []Range // Partial lines only: count==0 block spans clipped to this line
}

// Func is one top-level function or method with a body.
type Func struct {
	Name       string // "Get", "(*T).P", "(T).V"
	Line       int    // line of the func keyword
	Called     bool
	Statements Counter
}

// File is the analyzed coverage of one source file.
type File struct {
	Name, Rel string // profile name, report-relative path
	Src       []byte // original bytes
	Lines     []Line // Lines[i] is line i+1
	Funcs     []Func // in source order
	Metrics   Metrics
}

// pos is a (line, column) source position.
type pos struct{ line, col int }

func (a pos) less(b pos) bool {
	return a.line < b.line || (a.line == b.line && a.col < b.col)
}

// AnalyzeFile computes line, function and statement coverage of src from
// its profile blocks, following the normative rules of spec §5.3.
func AnalyzeFile(name, rel string, src []byte, blocks []profile.Block) (*File, error) {
	lines := splitLines(src)
	if err := checkBounds(rel, lines, blocks); err != nil {
		return nil, err
	}

	fset := token.NewFileSet()
	astFile, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", rel, err)
	}

	f := &File{Name: name, Rel: rel, Src: src, Lines: make([]Line, len(lines))}
	tokens := tokenSpans(src, lines)

	// Steps 4-5: line states from contributing blocks.
	type acc struct {
		covered, missed bool
		hits            int64
		ranges          []Range
	}
	accs := make([]acc, len(lines))
	for _, b := range blocks {
		if b.EndLine < b.StartLine || (b.EndLine == b.StartLine && b.EndCol <= b.StartCol) {
			continue // zero-width blocks contribute to no line
		}
		for l := b.StartLine; l <= b.EndLine; l++ {
			s, e := 1, math.MaxInt
			if l == b.StartLine {
				s = b.StartCol
			}
			if l == b.EndLine {
				e = b.EndCol
			}
			if !overlapsAny(tokens[l-1], s, e) {
				continue
			}
			a := &accs[l-1]
			a.hits = max(a.hits, b.Count)
			if b.Count > 0 {
				a.covered = true
			} else {
				a.missed = true
				a.ranges = append(a.ranges, Range{s, min(e, lines[l-1].textLen+1)})
			}
		}
	}
	for i, a := range accs {
		switch {
		case a.covered && a.missed:
			f.Lines[i] = Line{State: Partial, Hits: a.hits, Missed: mergeRanges(a.ranges)}
		case a.covered:
			f.Lines[i] = Line{State: Covered, Hits: a.hits}
		case a.missed:
			f.Lines[i] = Line{State: Uncovered}
		}
	}

	// Step 6: functions.
	sorted := slices.Clone(blocks)
	sort.SliceStable(sorted, func(i, j int) bool {
		return pos{sorted[i].StartLine, sorted[i].StartCol}.less(pos{sorted[j].StartLine, sorted[j].StartCol})
	})
	for _, d := range astFile.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		// After a //line directive, cover reports the function's blocks under
		// the directive's file name; those entries are skipped by the caller,
		// so the function belongs to no file here (spec §5.2).
		if fset.PositionFor(fd.Pos(), true).Filename != name {
			continue
		}
		lb, rb := fset.PositionFor(fd.Body.Lbrace, false), fset.PositionFor(fd.Body.Rbrace, false)
		lo, hi := pos{lb.Line, lb.Column}, pos{rb.Line, rb.Column}
		fn := Func{Name: funcName(fd), Line: fset.PositionFor(fd.Type.Func, false).Line}
		var entry int64
		first := true
		for _, b := range sorted {
			p := pos{b.StartLine, b.StartCol}
			if p.less(lo) || hi.less(p) {
				continue
			}
			if first {
				entry, first = b.Count, false
			}
			fn.Statements.Total += b.NumStmt
			if b.Count > 0 {
				fn.Called = true
				fn.Statements.Covered += b.NumStmt
			}
		}
		if fn.Line >= 1 && fn.Line <= len(f.Lines) {
			st := Uncovered
			if entry > 0 {
				st = Covered
			}
			f.Lines[fn.Line-1] = Line{State: st, Hits: entry}
		}
		f.Funcs = append(f.Funcs, fn)
	}

	// Step 7: metrics.
	for _, b := range blocks {
		f.Metrics.Statements.Total += b.NumStmt
		if b.Count > 0 {
			f.Metrics.Statements.Covered += b.NumStmt
		}
	}
	for _, l := range f.Lines {
		if l.State == NonCode {
			continue
		}
		f.Metrics.Lines.Total++
		if l.State != Uncovered {
			f.Metrics.Lines.Covered++
		}
	}
	for _, fn := range f.Funcs {
		f.Metrics.Functions.Total++
		if fn.Called {
			f.Metrics.Functions.Covered++
		}
	}
	return f, nil
}

// srcLine is one line of the source: its byte offset, its raw length
// (including a trailing '\r', excluding '\n') and its text length (without '\r').
type srcLine struct{ start, rawLen, textLen int }

func splitLines(src []byte) []srcLine {
	var out []srcLine
	for off := 0; off < len(src); {
		n := bytes.IndexByte(src[off:], '\n')
		if n < 0 {
			n = len(src) - off
		}
		l := srcLine{start: off, rawLen: n, textLen: n}
		if n > 0 && src[off+n-1] == '\r' {
			l.textLen--
		}
		out = append(out, l)
		off += n + 1
	}
	return out
}

func checkBounds(rel string, lines []srcLine, blocks []profile.Block) error {
	for _, b := range blocks {
		for _, p := range []pos{{b.StartLine, b.StartCol}, {b.EndLine, b.EndCol}} {
			if p.line < 1 || p.line > len(lines) || p.col < 1 || p.col > lines[p.line-1].rawLen+1 {
				return fmt.Errorf("%s: coverage block L%d is outside the file (source changed since profile was generated?)", rel, p.line)
			}
		}
	}
	return nil
}

// tokenSpans returns, per line, the column spans of tokens that make a line
// code: everything except comments, '{', '}', ':' and auto-inserted ';'.
// A token continuing past a line (raw strings) covers the rest of that line
// and the start of the next.
func tokenSpans(src []byte, lines []srcLine) [][]Range {
	out := make([][]Range, len(lines))
	fset := token.NewFileSet()
	tf := fset.AddFile("", -1, len(src))
	var s scanner.Scanner
	s.Init(tf, src, func(token.Position, string) {}, 0)
	lineOf := func(off int) int {
		return sort.Search(len(lines), func(i int) bool { return lines[i].start > off }) - 1
	}
	for {
		p, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		switch {
		case tok == token.LBRACE, tok == token.RBRACE, tok == token.COLON:
			continue
		case tok == token.SEMICOLON && lit == "\n":
			continue
		}
		off := tf.Offset(p)
		var end int
		switch {
		case tok == token.STRING && src[off] == '`':
			// lit has '\r' stripped; measure the raw source instead.
			if n := bytes.IndexByte(src[off+1:], '`'); n >= 0 {
				end = off + 1 + n + 1
			} else {
				end = len(src)
			}
		case lit != "":
			end = off + len(lit)
		default:
			end = off + len(tok.String())
		}
		if end <= off || len(lines) == 0 {
			continue
		}
		sl, el := lineOf(off), lineOf(end-1)
		if sl < 0 || el < 0 {
			continue
		}
		sc, ec := off-lines[sl].start+1, end-lines[el].start+1
		if sl == el {
			out[sl] = append(out[sl], Range{sc, ec})
			continue
		}
		out[sl] = append(out[sl], Range{sc, math.MaxInt})
		for l := sl + 1; l < el; l++ {
			out[l] = append(out[l], Range{1, math.MaxInt})
		}
		out[el] = append(out[el], Range{1, ec})
	}
	return out
}

func overlapsAny(spans []Range, s, e int) bool {
	for _, t := range spans {
		if max(s, t.Start) < min(e, t.End) {
			return true
		}
	}
	return false
}

// mergeRanges sorts rs and merges overlapping or adjacent ranges.
func mergeRanges(rs []Range) []Range {
	slices.SortFunc(rs, func(a, b Range) int { return a.Start - b.Start })
	out := rs[:0]
	for _, r := range rs {
		if n := len(out); n > 0 && r.Start <= out[n-1].End {
			out[n-1].End = max(out[n-1].End, r.End)
			continue
		}
		out = append(out, r)
	}
	return out
}

// funcName returns "Name", "(T).Name" or "(*T).Name", dropping type parameters.
func funcName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	star := ""
	for {
		switch x := t.(type) {
		case *ast.ParenExpr:
			t = x.X
			continue
		case *ast.StarExpr:
			star = "*"
			t = x.X
			continue
		case *ast.IndexExpr:
			t = x.X
			continue
		case *ast.IndexListExpr:
			t = x.X
			continue
		}
		break
	}
	recv := "?"
	if id, ok := t.(*ast.Ident); ok {
		recv = id.Name
	}
	return "(" + star + recv + ")." + fd.Name.Name
}
