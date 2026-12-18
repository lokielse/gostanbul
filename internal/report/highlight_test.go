package report

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lokielse/gostanbul/internal/analyze"
)

var tagRe = regexp.MustCompile(`<[^>]*>`)

func mkFile(src string) *analyze.File {
	n := strings.Count(src, "\n") + 1
	return &analyze.File{Src: []byte(src), Lines: make([]analyze.Line, n)}
}

// noText returns the concatenated text inside cstat-no spans, tags stripped.
func noText(t *testing.T, s string) string {
	t.Helper()
	var out strings.Builder
	depth := 0 // nesting depth inside cstat-no, 0 = outside
	var stack []bool
	rest := s
	for rest != "" {
		loc := tagRe.FindStringIndex(rest)
		if loc == nil {
			loc = []int{len(rest), len(rest)}
		}
		if depth > 0 {
			out.WriteString(rest[:loc[0]])
		}
		if loc[0] == len(rest) {
			break
		}
		tag := rest[loc[0]:loc[1]]
		switch {
		case strings.HasPrefix(tag, "</"):
			if stack[len(stack)-1] {
				depth--
			}
			stack = stack[:len(stack)-1]
		default:
			no := strings.Contains(tag, "cstat-no")
			if no {
				depth++
			}
			stack = append(stack, no)
		}
		rest = rest[loc[1]:]
	}
	return out.String()
}

func TestHighlightLineCount(t *testing.T) {
	f := mkFile("package p\n\nfunc F() int {\n\treturn 1 // hi\n}\n")
	f.Lines[3].Missed = []analyze.Range{{Start: 2, End: 10}}
	got, err := highlightLines(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(f.Lines) {
		t.Fatalf("got %d lines want %d", len(got), len(f.Lines))
	}
	for i, h := range got {
		s := string(h)
		if strings.Count(s, "<span") != strings.Count(s, "</span>") {
			t.Errorf("line %d unbalanced: %s", i+1, s)
		}
		if !utf8.ValidString(s) {
			t.Errorf("line %d invalid utf8", i+1)
		}
	}
	if !strings.Contains(string(got[2]), `class="k`) {
		t.Errorf("keyword not highlighted: %s", got[2])
	}
}

func TestHighlightMissedRange(t *testing.T) {
	f := mkFile("\tif fail { return 1 }")
	f.Lines[0].Missed = []analyze.Range{{Start: 12, End: 20}}
	got, _ := highlightLines(f)
	if g := noText(t, string(got[0])); g != "return 1" {
		t.Fatalf("got %q in %s", g, got[0])
	}
}

func TestHighlightMultibyte(t *testing.T) {
	line := "\ts := \"€✓\"; if x { return }"
	start := strings.Index(line, "return") + 1
	f := mkFile(line)
	f.Lines[0].Missed = []analyze.Range{{Start: start, End: start + len("return")}}
	got, _ := highlightLines(f)
	if !utf8.ValidString(string(got[0])) {
		t.Fatal("invalid utf8")
	}
	if g := noText(t, string(got[0])); g != "return" {
		t.Fatalf("got %q in %s", g, got[0])
	}
	// boundary inside a rune must not produce invalid UTF-8
	cut := strings.Index(line, "€") + 2 // mid-rune (1-based col => byte idx+1)
	f.Lines[0].Missed = []analyze.Range{{Start: cut, End: cut + 1}}
	got, _ = highlightLines(f)
	if !utf8.ValidString(string(got[0])) {
		t.Fatalf("invalid utf8: %q", got[0])
	}
}

func TestHighlightCRLF(t *testing.T) {
	f := mkFile("package p\r\n\r\nfunc F() {\r\n\treturn\r\n}\r\n")
	f.Lines[3].Missed = []analyze.Range{{Start: 2, End: 8}}
	got, _ := highlightLines(f)
	if len(got) != len(f.Lines) {
		t.Fatalf("got %d want %d", len(got), len(f.Lines))
	}
	for i, h := range got {
		if strings.ContainsAny(string(h), "\r\n") {
			t.Errorf("line %d has CR/LF: %q", i+1, h)
		}
	}
	if g := noText(t, string(got[3])); g != "return" {
		t.Errorf("got %q", g)
	}
}

func TestHighlightEscapes(t *testing.T) {
	f := mkFile("var s = \"<b>&\"")
	got, _ := highlightLines(f)
	if !strings.Contains(string(got[0]), "&lt;b&gt;&amp;") {
		t.Fatalf("not escaped: %s", got[0])
	}
}

func TestChromaCSSHasNoURLs(t *testing.T) {
	css := chromaCSS()
	if !strings.Contains(css, ".chroma") || strings.Contains(css, "http") {
		t.Fatalf("bad css: %.200s", css)
	}
	got, _ := highlightLines(mkFile("func F() {}"))
	m := regexp.MustCompile(`class="([^"]+)"`).FindStringSubmatch(string(got[0]))
	if m == nil || !strings.Contains(css, ".chroma ."+m[1]) {
		t.Fatalf("class %v not in css", m)
	}
}
