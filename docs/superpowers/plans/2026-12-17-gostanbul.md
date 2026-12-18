# gostanbul Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Go CLI that turns Go coverprofiles into an offline, Istanbul-style static HTML report (Statements / Functions / Lines) plus `summary.json`.

**Architecture:** A linear pipeline of small internal packages: `profile` (parse/merge/validate coverprofiles) → `resolve` (profile file names → local files) → `analyze` (per-file line/function/statement metrics, aggregation into packages) → `report` (html/template pages, chroma highlighting, embedded CSS/JS, summary.json). `cli` wires flags, git info and warnings; `main.go` at the repo root so `go install github.com/lokielse/gostanbul@latest` works.

**Tech Stack:** Go (go directive `1.26`, toolchain 1.27.5 installed), `golang.org/x/tools/cover`, `golang.org/x/mod/modfile`, `github.com/alecthomas/chroma/v2`, stdlib `html/template`, `embed`, `go/scanner`, `go/parser`.

**Spec:** `docs/superpowers/specs/2026-12-17-gostanbul-design.md` (read it; metric definitions in §5.3 are normative). Look target: `docs/mockups/layout-v2.html`, option A + source page.

## Global Constraints

- Module path `github.com/lokielse/gostanbul`; `go 1.26` in `go.mod`.
- Dependencies: only `golang.org/x/tools`, `golang.org/x/mod` (already a transitive dep of x/tools), `github.com/alecthomas/chroma/v2`. Everything else stdlib.
- Output is fully offline: no CDN, no external URLs in any generated file; all links relative.
- Pages must be readable without JS; JS only adds filter, sort, keyboard navigation, line highlight.
- Chroma emits CSS classes only (`html.WithClasses(true)`), never inline styles.
- Columns in profiles are 1-based **byte** offsets, end exclusive.
- Percent display: truncate to 2 decimals, trim trailing zeros (`78.38`, `92.3`, `100`); denominator 0 → `-`, no color class.
- Watermark classes: `< lo` → `low`, `lo ≤ p < hi` → `medium`, `≥ hi` → `high`; default `50,80`.
- Never exit non-zero for low coverage; only for errors.
- Repository content in English. README must contain "Inspired by Istanbul, not affiliated with istanbuljs."
- Commit messages end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **CRLF source files** (Windows checkouts): line splitting must not leak `\r` into rendered code nor shift column math → test in Task 3 and Task 6.
2. **Multibyte UTF-8 on a partial line** (e.g. Chinese string literal before an unexecuted one-line `return`): byte-offset range splitting must not cut a rune → test in Task 6.
3. **Absolute-path profile file names** (packages outside modules, `command-line-arguments`): must resolve to the file itself → test in Task 2.
4. **Output dir is a gh-pages checkout** with `.git/`, `CNAME`, unrelated files: they must survive regeneration → test in Task 7.
5. **HTML-special characters** in `-title` or file names, and metrics with denominator 0: escaped text and `-` cells, never broken markup or `NaN%` → test in Task 7.

---

### Task 1: Module scaffold and `profile` package

**Files:**
- Create: `go.mod`, `main.go` (temporary: `package main; func main() {}`), `.gitignore` (`/coverage/`, `*.out`)
- Create: `internal/profile/profile.go`, `internal/profile/covdata.go`
- Test: `internal/profile/profile_test.go`, `internal/profile/testdata/*.out`

**Interfaces:**
- Produces:
  ```go
  type Block struct { StartLine, StartCol, EndLine, EndCol, NumStmt int; Count int64 }
  type File struct { Name string; Blocks []Block }   // Name as in profile; Blocks sorted by (StartLine, StartCol)
  type Set struct { Mode string; Files []*File }     // Files sorted by Name
  func ParseFiles(paths []string) (*Set, error)       // parse each with cover.ParseProfiles, then Merge
  func Merge(sets ...*Set) (*Set, error)
  func ConvertCoverDirs(dirs []string, tmpDir string) (string, error) // runs `go tool covdata textfmt -i=<dirs joined by ,> -o <tmpDir>/covdata.out`, returns that path
  ```

- [ ] **Step 1: `go mod init github.com/lokielse/gostanbul`, set `go 1.26`, add `golang.org/x/tools`. Write failing tests:**
  - `TestMergeSetSumsMax`: two sets mode `set`, identical block counts 0 and 1 → merged count 1.
  - `TestMergeCountSums`: mode `count`, counts 3 and 4 → 7; mode `atomic` same.
  - `TestMergeModeMismatch`: `set` + `count` → error containing `mode`.
  - `TestMergeOverlapIsError`: same file, blocks `10.2,12.1` and `11.3,13.1` → error containing the file name and `source changed`.
  - `TestMergeAdjacentNotOverlap`: `10.2,11.5` and `11.5,12.1` → no error (end exclusive).
  - `TestParseFilesZeroWidthBlock`: testdata line `example.com/x/a.go:24.15,24.15 0 1` parses to `Block{24,15,24,15,0,1}`.
  - `TestParseFilesSortsAndMerges`: two testdata files → one `File` per name, sorted.
- [ ] **Step 2:** `go test ./internal/profile/` → FAIL (undefined).
- [ ] **Step 3: Implement.** Overlap check runs after merging, per file: sort blocks, error if `next.start < cur.end` and blocks are not identical (compare `(line,col)` tuples). Error text: `<name>: overlapping coverage blocks at L<a> and L<b> (source changed since profile was generated?)`.
- [ ] **Step 4: Write `TestConvertCoverDirs`** (skip if `go` not on PATH): create a tiny module in `t.TempDir()`, `go build -cover -o bin`, run it with `GOCOVERDIR` set, call `ConvertCoverDirs`, `ParseFiles` on the result → at least one block. Implement until green.
- [ ] **Step 5:** `go test ./internal/profile/ && go vet ./...` → PASS.
- [ ] **Step 6: Commit** `feat(profile): parse, merge and validate coverprofiles`.

### Task 2: `resolve` package

**Files:**
- Create: `internal/resolve/resolve.go`
- Test: `internal/resolve/resolve_test.go`

**Interfaces:**
- Produces:
  ```go
  var ErrNotFound = errors.New("source file not found")
  type Location struct { Abs string; Rel string; External bool } // Rel: slash path used in the report
  type Resolver struct { /* unexported */ }
  func New(dir string) (*Resolver, error)   // reads dir/go.mod with modfile.ModulePath; error if missing
  func (r *Resolver) Module() string
  func (r *Resolver) Resolve(name string) (Location, error) // wraps ErrNotFound when the file does not exist
  ```

Rules (in order): (1) `name` is absolute → `Abs=name`; `Rel` = path relative to `dir` if inside it, else `"_ext/" + strings.TrimPrefix(filepath.ToSlash(name), "/")`. (2) `name` has prefix `module + "/"` → `Abs = dir/<rest>`, `Rel = <rest>`. (3) otherwise external: `go list -find -json <path.Dir(name)>` (run in `dir`, cache per import path) → `Abs = <Dir>/<path.Base(name)>`, `Rel = "_ext/" + name`, `External=true`. In all cases a missing file → `fmt.Errorf("%s: %w", name, ErrNotFound)`.

- [ ] **Step 1: Write failing tests** using a temp module (`module example.com/m`, file `internal/a/a.go`):
  - `TestResolveModuleFile`: `example.com/m/internal/a/a.go` → `Rel "internal/a/a.go"`, `Abs` under the temp dir, `External false`.
  - `TestResolveAbsolutePath` (Review Focus 3): absolute path of an existing file inside dir → `Rel "internal/a/a.go"`; absolute path outside dir → `Rel` starts with `_ext/`.
  - `TestResolveMissing`: `example.com/m/nope.go` → `errors.Is(err, ErrNotFound)`.
  - `TestResolveExternal`: temp workspace with `go.work` using two modules `example.com/m` and `example.com/other`; resolving `example.com/other/b/b.go` from `m` → `External true`, `Rel "_ext/example.com/other/b/b.go"`.
  - `TestNewWithoutGoMod`: error mentioning `go.mod`.
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** implement per rules above; `go get golang.org/x/mod`.
- [ ] **Step 4:** `go test ./internal/resolve/` → PASS.
- [ ] **Step 5: Commit** `feat(resolve): map profile file names to local sources`.

### Task 3: `analyze` — single file metrics

**Files:**
- Create: `internal/analyze/metrics.go` (Counter, Metrics), `internal/analyze/file.go`
- Test: `internal/analyze/file_test.go`

**Interfaces:**
- Consumes: `profile.Block`.
- Produces:
  ```go
  type Counter struct { Covered, Total int }
  func (c Counter) Pct() float64          // 100*Covered/Total; 0 when Total==0
  func (c *Counter) Add(o Counter)
  type Metrics struct { Statements, Functions, Lines Counter }
  func (m *Metrics) Add(o Metrics)

  type LineState uint8
  const ( NonCode LineState = iota; Covered; Partial; Uncovered )
  type Range struct { Start, End int }   // 1-based byte columns on one line, End exclusive
  type Line struct { State LineState; Hits int64; Missed []Range } // Missed only for Partial lines: count==0 block spans clipped to this line
  type Func struct { Name string; Line int; Called bool; Statements Counter } // Name: "Get", "(*T).P", "(T).V"
  type File struct {
      Name, Rel string      // profile name, report-relative path
      Src     []byte        // original bytes
      Lines   []Line        // Lines[i] is line i+1; len == number of source lines
      Funcs   []Func        // in source order
      Metrics Metrics
  }
  func AnalyzeFile(name, rel string, src []byte, blocks []profile.Block) (*File, error)
  ```

Algorithm (spec §5.3, normative):
1. Split `src` on `\n`; a trailing `\r` on a line is not part of the line for column purposes beyond its own byte (it is never a token).
2. Error if any block's start/end lies beyond the file (line > count, or col > len(line)+1): `<rel>: coverage block L<n> is outside the file (source changed since profile was generated?)`.
3. Tokenize with `go/scanner` (mode `0`, comments skipped). For each token except `{ } :` and `;` auto-inserted (`lit == "\n"`), record its byte span per line (string literals may span lines — split per line).
4. A block contributes to line L if its span on L overlaps a recorded token span on L. Zero-width blocks contribute nowhere.
5. Line state from contributing blocks: all count>0 → Covered; mix → Partial (record `Missed` = spans of count==0 contributing blocks clipped to L); all 0 → Uncovered. `Hits` = max count.
6. Parse with `go/parser`; for each `FuncDecl` with `Body != nil`: blocks inside `[Body.Lbrace, Body.Rbrace]` belong to it. Entry count = count of its first block by position (zero-width included). Signature line (line of `FuncDecl.Type.Func`): State = Covered if entry>0 else Uncovered, `Hits` = entry, `Missed` nil — overrides step 5 for that line. `Called` = any block count>0. `Statements` from its blocks.
7. Metrics: Statements over all blocks; Lines = (Covered+Partial)/(non-NonCode); Functions = called/total FuncDecls with body.

- [ ] **Step 1: Write failing table tests** with inline Go sources and hand-written blocks (copy the verified Go 1.27 shapes):
  - `TestPctAndAdd`: `Counter{1962,2503}.Pct()` ≈ 78.386; `Counter{0,0}.Pct()==0`; Add sums.
  - `TestIfBodyUnexecutedNewStyle`: source of `func Get(fail bool) int {\n\tif fail {\n\t\treturn 0\n\t}\n\treturn 1\n}` with blocks `2.2,2.9 count1`, `3.3,4.1 count0`, `5.2,5.10 count1` → line1 Covered (signature, Hits 1), line2 Covered, line3 Uncovered, line4 NonCode, line5 Covered, line6 NonCode.
  - `TestIfBodyUnexecutedOldStyle`: same source, old-style blocks `2.2,2.10 count1`, `2.10,4.3 count0`, `5.2,5.10 count1` → identical states to the previous test (brace rule).
  - `TestOneLinePartial`: `\tif fail { return 1 }` with outer block count1 and inner `return` block count0 → Partial, `Missed` == the inner block's exact column range, Hits 1.
  - `TestEmptyFuncCalled`: `func Empty() {}` with block `1.15,1.15 0 1` → Func `Called true`, line1 Covered Hits 1; Statements `{0,0}`; Functions `{1,1}`.
  - `TestNeverCalled`: Func `Called false`, signature line Uncovered.
  - `TestMethodNames`: pointer and value receivers → `"(*T).P"`, `"(T).V"`; generic receiver `func (s *S[T]) M()` → `"(*S).M"`.
  - `TestClosureAttributedToEnclosing`: FuncLit blocks counted in the enclosing Func's Statements; package-level `var f = func() int { return 1 }` block counts in file Statements but no Func.
  - `TestCommentAndBlankLinesInsideBlock`: comment-only and blank lines inside a multi-line block range are NonCode.
  - `TestCRLF` (Review Focus 1): the `TestIfBodyUnexecutedNewStyle` source with `\r\n` → same states.
  - `TestBlockOutsideFile`: block at line 99 → error containing `source changed`.
- [ ] **Step 2:** `go test ./internal/analyze/` → FAIL.
- [ ] **Step 3:** implement `AnalyzeFile` per the algorithm.
- [ ] **Step 4:** run → PASS.
- [ ] **Step 5: Commit** `feat(analyze): per-file statement, line and function coverage`.

### Task 4: `analyze` — aggregation

**Files:**
- Create: `internal/analyze/report.go`
- Test: `internal/analyze/report_test.go`

**Interfaces:**
- Produces:
  ```go
  type Package struct { Path string; Files []*File; Metrics Metrics } // Path = path.Dir(file.Rel); "." for module root
  type Report struct {
      Title, Module, Mode string
      Packages []*Package   // sorted by Path; "." first
      Metrics  Metrics
      Skipped  []string     // profile names skipped with a warning, sorted
  }
  func Build(title, module, mode string, files []*File, skipped []string) *Report
  ```

- [ ] **Step 1: Failing tests:** `TestBuildGroupsAndSums` (3 files in 2 dirs + 1 root file → 3 packages, root `"."` first, package and total metrics are sums of numerators/denominators — assert exact Counters, not averaged pcts); `TestBuildSortsFiles` (files sorted by Rel inside a package).
- [ ] **Step 2:** run → FAIL. **Step 3:** implement. **Step 4:** run → PASS.
- [ ] **Step 5: Commit** `feat(analyze): aggregate files into packages and totals`.

### Task 5: `report` — formatting and `summary.json`

**Files:**
- Create: `internal/report/format.go`, `internal/report/summary.go`, `internal/report/options.go`
- Test: `internal/report/format_test.go`, `internal/report/summary_test.go`

**Interfaces:**
- Consumes: `analyze.Report`, `analyze.Counter`.
- Produces:
  ```go
  type GitInfo struct { Branch, Commit string }
  type Options struct {
      OutDir      string
      NoSource    bool
      Watermarks  [2]float64   // lo, hi
      Version     string       // e.g. "v0.1.0" or "dev"
      GeneratedAt time.Time
      Git         GitInfo
  }
  func FormatPct(c analyze.Counter) string             // "-" when Total==0
  func Level(c analyze.Counter, wm [2]float64) string  // "", "low", "medium", "high"
  func WriteSummary(w io.Writer, r *analyze.Report, opt Options) error
  ```

- [ ] **Step 1: Failing tests:**
  - `TestFormatPct`: `{1962,2503}`→`"78.38"`, `{12,13}`→`"92.3"`, `{5,5}`→`"100"`, `{99999,100000}`→`"99.99"`, `{0,10}`→`"0"`, `{0,0}`→`"-"`. (Use integer math `Covered*10000/Total` to truncate.)
  - `TestLevel`: wm `{50,80}`: 49.99→`low`, 50→`medium`, 79.99→`medium`, 80→`high`, Total 0→`""`.
  - `TestWriteSummary`: decode output; assert `schemaVersion==1`, `generator=="gostanbul <Version>"`, `generatedAt` RFC3339, `module`, `mode`, `total.statements` `{covered,total,pct}` with unrounded pct, `skipped`, `packages[].files[].path`; `git` key absent when `GitInfo{}`.
- [ ] **Step 2:** FAIL. **Step 3:** implement (JSON shape exactly as spec §5.7, 2-space indent). **Step 4:** PASS.
- [ ] **Step 5: Commit** `feat(report): percent formatting, watermarks and summary.json`.

### Task 6: `report` — highlighted source lines

**Files:**
- Create: `internal/report/highlight.go`
- Test: `internal/report/highlight_test.go`

**Interfaces:**
- Consumes: `analyze.File` (`Src`, `Lines[i].Missed`).
- Produces:
  ```go
  func highlightLines(f *analyze.File) ([]template.HTML, error) // one entry per source line, no trailing \r or \n
  func chromaCSS() string                                        // CSS for the chosen light style, class-based
  ```

Approach: lex the whole file with chroma's Go lexer (`lexers.Get("go")`), walk tokens tracking (line, byte col), split each token at newlines and at `Missed` range boundaries; emit `<span class="<chroma class>">…</span>`, and wrap the bytes inside a Missed range in `<span class="cstat-no">…</span>` (nest so tags stay balanced: close token span at range boundary, reopen after). HTML-escape text. Chroma's CSS class names via `chroma.StandardTypes` with the `chroma` prefix. Pick a light style close to the mockup (e.g. `github`); builder's call.

- [ ] **Step 1: Failing tests:**
  - `TestHighlightLineCount`: N-line source → N entries; each has balanced `<span`/`</span>` counts and passes `utf8.ValidString` (no extra HTML parser dependency).
  - `TestHighlightMissedRange`: line `\tif fail { return 1 }` with Missed `{12,20}` → the line's text inside `cstat-no` spans, concatenated with tags stripped, equals `return 1`.
  - `TestHighlightMultibyte` (Review Focus 2): line `\ts := "中文"; if x { return }` with Missed covering exactly `return` → stripped `cstat-no` text == `return`, output is valid UTF-8.
  - `TestHighlightCRLF` (Review Focus 1): CRLF source → no entry contains `\r`.
  - `TestHighlightEscapes`: string literal `"<b>&"` appears as `&lt;b&gt;&amp;`.
  - `TestChromaCSSHasNoURLs`: `chromaCSS()` contains `.chroma` and no `http`.
- [ ] **Step 2:** FAIL. **Step 3:** implement. **Step 4:** PASS.
- [ ] **Step 5: Commit** `feat(report): syntax highlighting with inline uncovered ranges`.

### Task 7: `report` — pages, assets, `Write`

**Files:**
- Create: `internal/report/write.go`, `internal/report/templates/{layout,index,file}.tmpl`, `internal/report/assets/gostanbul.css`, `internal/report/assets/gostanbul.js`
- Test: `internal/report/write_test.go`, `internal/report/testdata/golden/{index,pkg,file,file-nosource}.html`

**Interfaces:**
- Consumes: Tasks 4–6.
- Produces: `func Write(r *analyze.Report, opt Options) error`

Output (spec §5.5): `index.html` (summary + rows for every non-root package **and** each root-package file), `<pkg>/index.html` (rows per file), `<rel>.html` per file, `assets/gostanbul.css` (static CSS + `chromaCSS()` appended), `assets/gostanbul.js`, `summary.json`. Only these paths are written; nothing is deleted. Links relative, computed from page depth (`strings.Repeat("../", depth)`).

Page content (spec §5.6, look of mockup v2 option A — copy its palette/vars):
- Header: breadcrumb `All files / internal/store db.go` (each segment a link), summary `<b>78.38%</b> Statements <span class="fraction">1962/2503</span>` for Statements, Functions, Lines; status bar `div.status-line.<level>` by statements.
- Index/package tables: columns `File | bar | Statements | x/y | Functions | x/y | Lines | x/y`; each `<td>` metric cell has the `Level` class, each `<tr>` the statements level; `data-value` attributes with raw numbers for JS sorting; rows pre-sorted by name; `<input id="filter" placeholder="Filter:">`.
- Reserve `<!-- widgets -->` slot between summary and table on index (spec: option B later).
- File page: table/grid of lines: `<a id="L44" href="#L44">44</a>`, hit cell (`12x`, `0x`, empty for NonCode), code cell; line classes `cline-yes|cline-no|cline-partial|cline-neutral`; `not called` tag (`<span class="fn-tag">not called</span>`) after the signature line of uncalled funcs. Hint text `Press n or j to go to the next uncovered block, b, p or k for the previous block.`
- NoSource file page: summary + function table `Function | Line | Statements | x/y | Called`; **no** source text anywhere (assert).
- Footer: `Code coverage generated by gostanbul <Version> at <GeneratedAt "2006-01-02 15:04">` + ` · <branch> @ <commit[:7]>` when Git non-empty.
- JS (vanilla, no deps): filter rows by case-insensitive substring of the name cell; click header to sort by `data-value` asc/desc; on file pages `n`/`j` next region, `b`/`p`/`k` previous, wrapping (region = maximal run of `cline-no`/`cline-partial` rows, `cline-neutral` rows don't break a run); highlight the `:target` line and the current region.

- [ ] **Step 1: Failing tests** with a hand-built `analyze.Report` (2 packages + root file; fixed `GeneratedAt`, `Version "test"`, `Git{"main","a1b2c3d4"}`) written to `t.TempDir()`:
  - `TestWriteGolden`: compare `index.html`, `internal/store/index.html`, `internal/store/db.go.html` against goldens; `-update` flag regenerates.
  - `TestWriteNoSource`: `NoSource:true` → file page golden; no file contains a distinctive source string from `Src`.
  - `TestWriteOffline`: no generated file contains `http://` or `https://`; every `<script src=` / `<link href=` points into `assets/`.
  - `TestWritePreservesForeignFiles` (Review Focus 4): pre-create `.git/HEAD`, `CNAME`, `old/keep.txt` → still present, unchanged.
  - `TestWriteEscapes` (Review Focus 5): `Title "<b>x</b>"` and file `Rel "a/<x>.go"` appear escaped; a file with `Functions {0,0}` shows `-` in its cells and has no level class; no output contains `NaN`.
  - `TestWriteRelativeLinks`: from `internal/store/db.go.html`, the stylesheet href is `../../assets/gostanbul.css` and breadcrumb links `../../index.html`, `index.html`.
- [ ] **Step 2:** FAIL. **Step 3:** implement templates, assets (`//go:embed templates assets`), `Write`. **Step 4:** PASS; inspect a golden in a browser once to check it resembles the mockup.
- [ ] **Step 5: Commit** `feat(report): Istanbul-style HTML pages and embedded assets`.

### Task 8: `cli` wiring and end-to-end verification against Go tools

**Files:**
- Create: `internal/cli/cli.go`, `internal/cli/git.go`; Modify: `main.go`
- Test: `internal/cli/cli_test.go`, `internal/cli/e2e_test.go`, `testdata/sample/...`

**Interfaces:**
- Consumes: all previous packages.
- Produces:
  ```go
  func Run(args []string, dir string, stdout, stderr io.Writer) int  // dir = working directory
  func detectGit(dir string, getenv func(string) string) report.GitInfo
  var Version = "dev" // in cli; Run uses debug.ReadBuildInfo().Main.Version when Version=="dev" and it is not "(devel)"
  ```
  `main.go`: `os.Exit(cli.Run(os.Args[1:], cwd, os.Stdout, os.Stderr))`.

Flags exactly as spec §5.1 (`-profile` repeatable, default `coverage.out` only when neither `-profile` nor `-coverdir` given; `-coverdir` repeatable; `-o` default `coverage`; `-title` default module path; `-no-source`; `-watermarks` default `50,80`, must parse to `0 ≤ lo < hi ≤ 100`; `-exclude` repeatable, `path.Match` on `Location.Rel`; `-version`). Flow: profiles → resolve each file (skip + stderr `warning: skipping <name>: <reason>` for non-`.go` names and `ErrNotFound`) → exclude → `AnalyzeFile` → `Build` → `Write`. On success print `wrote <OutDir>/index.html (statements 78.38%)` to stdout. Exit 0 success, 1 runtime error, 2 usage error.
`detectGit`: branch from `GITHUB_HEAD_REF` || `GITHUB_REF_NAME`, commit from `GITHUB_SHA`; else `git rev-parse --abbrev-ref HEAD` / `git rev-parse HEAD` in dir; failures → empty silently.

`testdata/sample` (own `go.mod`, `module example.com/sample`, `go 1.26`): root `sample.go` (package-level closure; `Get` with multi-line unexecuted `if` body, one-line partial `if`, a closure inside, a Chinese string literal, a comment inside a block; `Empty`; `Never`), `sample_test.go`; `clean/clean.go` (no package-level closures; pointer and value receiver methods, a called and an uncalled method, a `switch` with an unexecuted case) + `clean/clean_test.go`; `gen/parser.go` containing a `//line parser.y:1` directive before a function exercised by a test (yields a non-`.go` profile entry).

- [ ] **Step 1: Failing unit tests** (`cli_test.go`): `TestUsageErrors` (bad `-watermarks 80,50` → exit 2, message on stderr); `TestMissingProfile` → exit 1 with the path in stderr; `TestDetectGitEnv` (env wins, `GITHUB_HEAD_REF` over `GITHUB_REF_NAME`); `TestVersionFlag` prints `gostanbul dev`.
- [ ] **Step 2: Failing e2e tests** (`e2e_test.go`, skip if `go` missing; copy `testdata/sample` to temp dir first):
  - `TestE2EMatchesGoTestCover`: run `go test -cover -coverprofile=c.out ./...` there and keep its stdout; then `Run([-profile c.out -o out], …)` → exit 0. Assert (a) `summary.json` total statement counters equal Σcovered/Σtotal recomputed straight from `c.out` with `x/tools/cover` (exact), excluding the skipped `gen/` entries; (b) for packages `example.com/sample` and `example.com/sample/clean`, the `coverage: X% of statements` value printed by `go test` equals the package's statement pct formatted `%.1f`.
  - `TestE2EMatchesCoverFunc`: `go test -coverprofile=clean.out ./clean/` and `go tool cover -func=clean.out` → total `%.1f` equals summary total; for every function line `file:line: name pct`, the gostanbul Func at that file+line has `Statements.Pct()` formatted `%.1f` equal, skipping functions with `Statements.Total==0`.
  - `TestE2ESkipsLineDirective`: stderr contains `warning: skipping` and `parser.y`; `summary.json` `skipped` lists it; exit 0.
  - `TestE2EExclude`: `-exclude 'clean/*'` → no `clean/` package in summary, totals lower.
  - `TestE2ECoverDir`: build sample with `-cover`, run with `GOCOVERDIR`, `Run([-coverdir dir])` → exit 0, index exists.
  - `TestE2EPartialLineRendered`: generated `sample.go.html` contains `cline-partial` and `cstat-no`, and the signature line of `Never` carries `not called`.
- [ ] **Step 3:** FAIL. **Step 4:** implement `cli`, `git.go`, `main.go`. **Step 5:** `go test ./... && go vet ./...` → PASS.
- [ ] **Step 6:** Manual check: `go test -coverprofile=coverage.out ./... && go run . && open coverage/index.html`; verify in a browser that filter, sort, `n`/`j`/`b`/`k`, `#L` targets work and the look matches mockup v2 option A.
- [ ] **Step 7: Commit** `feat(cli): wire pipeline with flags, git info and e2e checks`.

### Task 9: Docs and CI

**Files:**
- Modify: `README.md`; Create: `docs/examples/github-pages.yml`, `.github/workflows/ci.yml`

- [ ] **Step 1:** `README.md`: one-line pitch, the disclaimer verbatim "Inspired by Istanbul, not affiliated with istanbuljs.", install (`go install github.com/lokielse/gostanbul@latest`; note private repo needs `GOPRIVATE=github.com/lokielse/*`), quick start, flag table (from spec §5.1), metric definitions summary (statements = `go test -cover`; lines incl. partial; functions = FuncDecls), and a **warning**: gh-pages sites are public, use `-no-source` for private code.
- [ ] **Step 2:** `docs/examples/github-pages.yml`: on push to main: checkout, `actions/setup-go` (`go-version-file: go.mod`), `go test -coverprofile=coverage.out ./...`, `go run github.com/lokielse/gostanbul@latest -o coverage`, `actions/upload-pages-artifact` (path `coverage`), `actions/deploy-pages`; permissions `pages: write`, `id-token: write`.
- [ ] **Step 3:** `.github/workflows/ci.yml`: on push/PR: `go vet ./...`, `go test ./...`, dogfood `go test -coverprofile=coverage.out ./... && go run . -o coverage`, upload `coverage/` as a build artifact.
- [ ] **Step 4:** Validate YAML parses (`python3 -c 'import yaml,sys;[yaml.safe_load(open(f)) for f in sys.argv[1:]]' …` or `actionlint` if available); `go test ./...` still PASS.
- [ ] **Step 5: Commit** `docs: README, gh-pages example workflow and CI`.
