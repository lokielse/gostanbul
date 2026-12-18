package report

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/lokielse/gostanbul/internal/analyze"
)

const chromaStyle = "github"

type segment struct {
	class string
	text  string
}

// tokenClass maps a token type to its chroma CSS class (no prefix), the same
// mapping the chroma HTML formatter uses with WithClasses(true).
func tokenClass(t chroma.TokenType) string {
	for t != 0 {
		if cls, ok := chroma.StandardTypes[t]; ok {
			return cls
		}
		t = t.Parent()
	}
	return chroma.StandardTypes[t]
}

// highlightLines renders each source line of f as HTML, one entry per line,
// with no trailing \r or \n. Bytes inside Missed ranges are wrapped in
// <span class="cstat-no">.
func highlightLines(f *analyze.File) ([]template.HTML, error) {
	lexer := lexers.Get("go")
	if lexer == nil {
		return nil, fmt.Errorf("chroma: go lexer not found")
	}
	src := string(bytes.ReplaceAll(f.Src, []byte("\r\n"), []byte("\n")))
	it, err := lexer.Tokenise(nil, src)
	if err != nil {
		return nil, err
	}
	lines := make([][]segment, 1, len(f.Lines))
	for tok := it(); tok != chroma.EOF; tok = it() {
		cls := tokenClass(tok.Type)
		rest := tok.Value
		for rest != "" {
			i := strings.IndexByte(rest, '\n')
			if i < 0 {
				lines[len(lines)-1] = append(lines[len(lines)-1], segment{cls, rest})
				break
			}
			if i > 0 {
				lines[len(lines)-1] = append(lines[len(lines)-1], segment{cls, rest[:i]})
			}
			lines = append(lines, nil)
			rest = rest[i+1:]
		}
	}
	out := make([]template.HTML, len(f.Lines))
	for i := range f.Lines {
		var segs []segment
		if i < len(lines) {
			segs = lines[i]
		}
		out[i] = template.HTML(renderLine(segs, f.Lines[i].Missed))
	}
	return out, nil
}

func renderLine(segs []segment, missed []analyze.Range) string {
	var text strings.Builder
	for _, s := range segs {
		text.WriteString(s.text)
	}
	full := text.String()
	// Convert ranges to 0-based byte offsets snapped to rune boundaries.
	type span struct{ s, e int }
	var rs []span
	for _, r := range missed {
		s, e := snap(full, r.Start-1), snap(full, r.End-1)
		if e > s {
			rs = append(rs, span{s, e})
		}
	}
	var b strings.Builder
	pos, ri := 0, 0
	inNo := false
	for _, seg := range segs {
		t := seg.text
		for t != "" {
			// state change point within this piece
			n := len(t)
			if !inNo && ri < len(rs) && rs[ri].s < pos+n && rs[ri].s >= pos {
				n = rs[ri].s - pos
			} else if inNo && rs[ri].e < pos+n {
				n = rs[ri].e - pos
			}
			if n > 0 {
				if seg.class != "" {
					fmt.Fprintf(&b, `<span class="%s">%s</span>`, seg.class, html.EscapeString(t[:n]))
				} else {
					b.WriteString(html.EscapeString(t[:n]))
				}
				t = t[n:]
				pos += n
			}
			if !inNo && ri < len(rs) && pos == rs[ri].s {
				b.WriteString(`<span class="cstat-no">`)
				inNo = true
			} else if inNo && pos == rs[ri].e {
				b.WriteString(`</span>`)
				inNo = false
				ri++
			}
		}
		// a range may begin/end exactly at a segment boundary handled above
	}
	if inNo {
		b.WriteString(`</span>`)
	}
	return b.String()
}

// snap clamps off to [0,len(s)] and moves it back to a rune boundary.
func snap(s string, off int) int {
	if off < 0 {
		return 0
	}
	if off > len(s) {
		return len(s)
	}
	for off > 0 && off < len(s) && !utf8.RuneStart(s[off]) {
		off--
	}
	return off
}

// chromaCSS returns class-based CSS for the chosen light style.
func chromaCSS() string {
	var b bytes.Buffer
	if err := chromahtml.New(chromahtml.WithClasses(true)).WriteCSS(&b, styles.Get(chromaStyle)); err != nil {
		return ""
	}
	return b.String()
}
