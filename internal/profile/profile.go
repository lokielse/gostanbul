// Package profile parses, merges and validates Go coverprofiles.
package profile

import (
	"fmt"
	"sort"

	"golang.org/x/tools/cover"
)

// Block is one coverage block. Columns are 1-based byte offsets, end exclusive.
type Block struct {
	StartLine, StartCol, EndLine, EndCol, NumStmt int
	Count                                         int64
}

// File holds the blocks of one source file, sorted by (StartLine, StartCol).
type File struct {
	Name   string // as written in the profile
	Blocks []Block
}

// Set is a parsed (possibly merged) profile; Files are sorted by Name.
type Set struct {
	Mode  string
	Files []*File
}

// ParseFiles parses each profile with cover.ParseProfiles and merges them.
func ParseFiles(paths []string) (*Set, error) {
	sets := make([]*Set, 0, len(paths))
	for _, p := range paths {
		profs, err := cover.ParseProfiles(p)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", p, err)
		}
		s := &Set{}
		for _, pr := range profs {
			if s.Mode == "" {
				s.Mode = pr.Mode
			}
			f := &File{Name: pr.FileName}
			for _, b := range pr.Blocks {
				f.Blocks = append(f.Blocks, Block{b.StartLine, b.StartCol, b.EndLine, b.EndCol, b.NumStmt, int64(b.Count)})
			}
			s.Files = append(s.Files, f)
		}
		sets = append(sets, s)
	}
	return Merge(sets...)
}

type blockKey struct{ sl, sc, el, ec int }

// Merge combines sets. Identical blocks are combined (max in set mode, sum
// otherwise); overlapping non-identical blocks in one file are an error.
func Merge(sets ...*Set) (*Set, error) {
	out := &Set{}
	byName := map[string]map[blockKey]*Block{}
	for _, s := range sets {
		if s == nil {
			continue
		}
		if out.Mode == "" {
			out.Mode = s.Mode
		} else if s.Mode != "" && s.Mode != out.Mode {
			return nil, fmt.Errorf("cannot merge profiles with different mode: %q vs %q", out.Mode, s.Mode)
		}
		for _, f := range s.Files {
			m := byName[f.Name]
			if m == nil {
				m = map[blockKey]*Block{}
				byName[f.Name] = m
			}
			for _, b := range f.Blocks {
				k := blockKey{b.StartLine, b.StartCol, b.EndLine, b.EndCol}
				cur, ok := m[k]
				if !ok {
					nb := b
					m[k] = &nb
					continue
				}
				if cur.NumStmt != b.NumStmt {
					return nil, fmt.Errorf("%s: inconsistent statement count for block at L%d.%d (source changed since profile was generated?)", f.Name, b.StartLine, b.StartCol)
				}
				if out.Mode == "set" {
					cur.Count = max(cur.Count, b.Count)
				} else {
					cur.Count += b.Count
				}
			}
		}
	}
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f := &File{Name: n}
		for _, b := range byName[n] {
			f.Blocks = append(f.Blocks, *b)
		}
		sort.Slice(f.Blocks, func(i, j int) bool {
			a, b := f.Blocks[i], f.Blocks[j]
			if a.StartLine != b.StartLine {
				return a.StartLine < b.StartLine
			}
			if a.StartCol != b.StartCol {
				return a.StartCol < b.StartCol
			}
			if a.EndLine != b.EndLine {
				return a.EndLine < b.EndLine
			}
			return a.EndCol < b.EndCol
		})
		for i := 1; i < len(f.Blocks); i++ {
			cur, next := f.Blocks[i-1], f.Blocks[i]
			if next.StartLine < cur.EndLine || (next.StartLine == cur.EndLine && next.StartCol < cur.EndCol) {
				return nil, fmt.Errorf("%s: overlapping coverage blocks at L%d and L%d (source changed since profile was generated?)", n, cur.StartLine, next.StartLine)
			}
		}
		out.Files = append(out.Files, f)
	}
	return out, nil
}
