package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lokielse/gostanbul/internal/analyze"
)

func sampleReport() *analyze.Report {
	m := analyze.Metrics{
		Statements: analyze.Counter{Covered: 1, Total: 3},
		Functions:  analyze.Counter{Covered: 1, Total: 1},
		Lines:      analyze.Counter{},
	}
	f := &analyze.File{Name: "x/db.go", Rel: "internal/store/db.go", Metrics: m}
	return &analyze.Report{
		Module: "github.com/x/proj", Mode: "set", Metrics: m,
		Packages: []*analyze.Package{{Path: "internal/store", Files: []*analyze.File{f}, Metrics: m}},
	}
}

func TestWriteSummary(t *testing.T) {
	r := sampleReport()
	r.Skipped = []string{"parser.y"}
	opt := Options{Version: "v0.1.0", GeneratedAt: time.Date(2026, 12, 17, 1, 2, 3, 0, time.UTC)}
	var buf bytes.Buffer
	if err := WriteSummary(&buf, r, opt); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "\n  \"schemaVersion\": 1") {
		t.Errorf("not 2-space indented:\n%s", buf.String())
	}
	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["schemaVersion"].(float64) != 1 || got["generator"] != "gostanbul v0.1.0" ||
		got["generatedAt"] != "2026-12-17T01:02:03Z" || got["module"] != "github.com/x/proj" || got["mode"] != "set" {
		t.Errorf("header wrong: %v", got)
	}
	if _, ok := got["git"]; ok {
		t.Error("git should be absent")
	}
	st := got["total"].(map[string]any)["statements"].(map[string]any)
	if st["covered"].(float64) != 1 || st["total"].(float64) != 3 || st["pct"].(float64) != 100.0/3 {
		t.Errorf("statements = %v", st)
	}
	if p := got["total"].(map[string]any)["lines"].(map[string]any)["pct"].(float64); p != 0 {
		t.Errorf("zero-total pct = %v", p)
	}
	if s := got["skipped"].([]any); len(s) != 1 || s[0] != "parser.y" {
		t.Errorf("skipped = %v", s)
	}
	pkg := got["packages"].([]any)[0].(map[string]any)
	if pkg["path"] != "internal/store" {
		t.Errorf("pkg path = %v", pkg["path"])
	}
	file := pkg["files"].([]any)[0].(map[string]any)
	if file["path"] != "internal/store/db.go" || file["total"] == nil {
		t.Errorf("file = %v", file)
	}
}

func TestWriteSummaryGitAndEmptySkipped(t *testing.T) {
	var buf bytes.Buffer
	opt := Options{Git: GitInfo{Branch: "main", Commit: "abc"}}
	if err := WriteSummary(&buf, sampleReport(), opt); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	g := got["git"].(map[string]any)
	if g["branch"] != "main" || g["commit"] != "abc" {
		t.Errorf("git = %v", g)
	}
	if s, ok := got["skipped"].([]any); !ok || len(s) != 0 {
		t.Errorf("skipped should be empty array, got %v", got["skipped"])
	}
}
