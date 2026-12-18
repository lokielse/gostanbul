# gostanbul — Design

- Date: 2026-12-17
- Status: approved; implemented
- Repo: `github.com/lokielse/gostanbul` (private)
- Mockups: `docs/mockups/layout-v2.html` (option A + source page are the target look)

## 1. Intent

`go tool cover -html` produces a single dark page with a `<select>` file switcher and 11 shades of
coloring. There is no directory overview, no summary table, no function-level stats, no filtering,
no keyboard navigation. Istanbul (JS) reports are far more useful because of **information density**:
multiple metrics per row, drill-down from project → directory → file, hit counts per line, and
keyboard jumps between uncovered code.

gostanbul is a Go CLI that turns Go coverage data into an Istanbul-style static HTML report, so that
a Go developer opening the report can immediately see **where tests are missing**, not just a total
percentage. It is used both locally and in CI (published to gh-pages).

The README must state: "Inspired by Istanbul, not affiliated with istanbuljs."

## 2. Goals, non-goals, anti-goals

### Goals

1. Read one or more Go coverprofiles (and optionally a `GOCOVERDIR`) and write a self-contained
   report directory.
2. Three metrics everywhere: **Statements, Functions, Lines** (no Branches — Go has no branch data).
3. Pages: project index → package page → file page, Istanbul look and feel (option A in mockup v2).
4. File page shows per-line hit counts (`3x` / `0x`), uncovered lines red, partially covered lines
   yellow, uncovered column ranges highlighted inline, syntax highlighting, "function not called" tag.
5. Keyboard navigation on file pages: `n`/`j` next uncovered region, `b`/`p`/`k` previous.
6. Stable, linkable URLs: `internal/store/db.go.html#L44`.
7. Fully offline: no CDN, no network requests; works from `file://` and from gh-pages.
8. Statement totals **exactly** match `go tool cover -func` (enforced by tests).
9. Emit `summary.json` for future tooling (badges, history), not consumed by the HTML.
10. Ship an example GitHub Actions workflow that publishes the report to gh-pages.

### Non-goals (v1)

- Branch coverage, PR comments, diff/patch coverage, history/trends.
- Threshold enforcement / failing CI (go-test-coverage already does this).
- Other output formats (lcov, cobertura, JSON beyond `summary.json`).
- Dark theme (Istanbul is light-only; can be added later via `prefers-color-scheme`).
- Option B widgets (package heatmap, "functions most worth testing" ranking). The index template
  reserves a slot between the summary and the table so they can be added later; ranking first.
- A published reusable GitHub Action (only an example workflow file).

### Anti-goals (failure even if it "works")

- A line rendered green while part of it never executed.
- Numbers that disagree with `go tool cover`.
- Any runtime network dependency, or requiring Node/npm to build or run.
- A heavy SPA; pages must be plain HTML that render without JS (JS only adds filter/sort/keys).

## 3. Constraints

- Implementation language: **Go**. Installable with `go install github.com/lokielse/gostanbul@latest`
  (works once the user has repo access; repo is private for now).
- `go` directive in `go.mod`: oldest still-supported Go release (currently `go 1.26`).
- Dependencies kept small: `golang.org/x/tools` (cover profile parsing), `github.com/alecthomas/chroma/v2`
  (highlighting). Everything else stdlib.
- Assets (CSS/JS) embedded with `embed`; copied into the output dir.
- Must work when run from the module root of the project under test (the normal `go test` location).

## 4. Approaches considered

| Approach | Trade-offs | Decision |
|---|---|---|
| ① Static HTML per page via `html/template` + small vanilla JS | Stable URL per file, works on `file://` and gh-pages, no frontend toolchain; interactivity limited to filter/sort/keyboard | **Chosen** |
| ② SPA (bundled frontend + JSON data) | Richer interaction (tree tables, global search); needs Node toolchain, heavy output, `file://` fetch problems | Rejected |

Page layout: option A ("pure Istanbul") chosen over B (Istanbul + dashboard widgets) and the
earlier IDE-style / dashboard layouts (mockup v1).

## 5. Decided design

### 5.1 CLI

```
gostanbul [flags]

  -profile path      coverprofile to read; repeatable (default: coverage.out)
  -coverdir dir      read a GOCOVERDIR instead (via `go tool covdata textfmt`); repeatable
  -o dir             output directory (default: coverage)
  -title string      report title (default: module path)
  -no-source         omit source code from the report
  -watermarks lo,hi  coloring thresholds in percent (default: 50,80)
  -exclude glob      exclude files by module-relative path glob; repeatable
  -version
```

- `-profile` and `-coverdir` may be combined; all inputs are merged.
- The output directory is created if missing; existing gostanbul output in it is overwritten
  (files we don't generate are left alone).
- Exit non-zero only on errors (bad input, unresolvable files, mixed modes). Never on low coverage.

### 5.2 Input merging and validation

- Mode must be identical across inputs (`set`, `count`, `atomic`); otherwise error.
- Identical blocks (same file + range) across inputs: `set` → max, `count`/`atomic` → sum.
- Prefer `golang.org/x/tools/cover.ParseProfiles` for parsing.
- Within one instrumented build, blocks never overlap (cover leaves gaps at closures). After merging
  inputs, any two **non-identical overlapping** blocks in the same file, or a block whose range lies
  outside the current source file, mean the source changed between runs: **error**, naming the file
  ("source changed since profile was generated?"). No best-effort rendering.
- Profile entries whose file is not a `.go` file (produced by `//line` directives, e.g. goyacc,
  templ) or cannot be found: **skip with a warning** on stderr, exclude from all totals, and list
  them under `skipped` in `summary.json`.

### 5.3 Metrics (definitions are normative)

Terminology: a *block* is one profile entry `file:sl.sc,el.ec numStmt count`. A source line may be
touched by several blocks. Columns are 1-based **byte** offsets; the end position is exclusive.
Note that cover instruments empty blocks too (`numStmt=0` with a real count; an empty function
yields a zero-width block such as `a.go:24.15,24.15 0 1`), so every function with a body has at
least one block. Verified with Go 1.27.5: body blocks start at the first statement and end at
column 1 of the closing-brace line (e.g. `11.3,12.1`), so they no longer include braces; older Go
versions started body blocks at `{` and ended after `}`. Both shapes must be handled.

- **Statements**: `Σ numStmt of blocks with count>0 / Σ numStmt`, over **all** blocks in the
  profile. This is the number `go test -cover` prints and what Codecov etc. report. (`go tool cover
  -func` only sums blocks inside `FuncDecl`s, so it differs when package-level `var x = func(){…}`
  closures exist — verified: 54.5% vs 60.0% on a sample; see §6 for how this is tested.)
- **Lines**:
  - A block *contributes* to a line if its column range on that line overlaps at least one token
    other than comments and the punctuation `{`, `}`, `:`, determined with `go/scanner`.
    Zero-width blocks contribute to no line. Reason: with old-style ranges (from `{` to after `}`)
    every `if err != nil {` line with an unexecuted body would otherwise look partial and every lone
    `}` uncovered — contradicting the mockup and Istanbul. With new-style ranges the rule is a no-op.
  - Function signature line: the line of a `FuncDecl`'s `func` keyword is a code line whose hit
    count is the function's *entry count* — the count of the function's first block by position
    (zero-width blocks included, so `func Empty() {}` shows its real count). It is covered if that
    count >0, otherwise uncovered. This makes the signature show `3x`, and the `not called` tag sit
    on a red line, as in the mockup. Its state is computed from the entry count alone, ignoring
    other blocks on the line (one-line functions are an accepted approximation).
  - A *code line* is a line with at least one contributing block. Blank, comment-only, and
    brace-only lines (`}`, `} else {`) are not code lines.
  - Each code line has a state: **covered** (all contributing blocks count>0), **partial** (some >0,
    some =0, e.g. `if err != nil { return err }` on one line), **uncovered** (all =0).
  - Line hit count shown in the gutter = max count among contributing blocks.
  - Line metric = `(covered + partial) / code lines` — matches Istanbul/lcov "line was executed"
    semantics. Partial lines are still visually flagged (yellow) so nothing is hidden.
- **Functions**:
  - A function is a top-level `FuncDecl` with a body (functions and methods), matching
    `go tool cover -func`. Closures (`FuncLit`) inside a `FuncDecl` are attributed to it, not counted
    separately. Package-level closures belong to no function (their blocks still count toward
    statements and lines).
  - A function is *called* if any of its blocks (including `numStmt=0` blocks) has count>0. Empty
    functions are therefore included and correctly reported called / not called.
  - Function metric = called / total.
- `-exclude`d files are removed from every total.
- Aggregation: package = sum over its files; project = sum over all files. Percentages are computed
  from summed numerators/denominators, never averaged.
- Percent display: two decimals, truncated not rounded (so 99.999% never shows 100.00%), trailing
  zeros trimmed like Istanbul (`100%`, `92.3%`). A metric with denominator 0 shows `-` and is uncolored.
- Coloring per metric cell and per row (row uses Statements): `<lo` red, `lo..hi` yellow, `≥hi` green.

### 5.4 Source resolution

- Profile file names are import paths (`github.com/x/proj/internal/store/db.go`).
- Read the main module path from `go.mod` in the working directory and map to local paths.
- For files outside the main module (e.g., `-coverpkg` covering other modules / workspaces),
  resolve via `go list -json` on the package import paths. In the report they live under
  `_ext/<full import path>/…` and are listed by full import path in the same flat package list.
- Source is always needed for analysis (lines and functions require parsing); `-no-source` affects
  output only. Non-`.go` names and files that cannot be found are skipped with a warning on stderr, excluded from totals and listed under `skipped` in `summary.json` (see §5.2); other resolution failures (e.g. `go` cannot run) are errors.

### 5.5 Report structure

```
coverage/
  index.html                      project page: summary + table of packages
  internal/store/index.html       package page: summary + table of files
  internal/store/db.go.html       file page
  assets/gostanbul.css
  assets/gostanbul.js
  summary.json
```

- Paths are module-relative. The root package's page is `index.html` itself when the module root
  contains Go files: in that case the project index lists packages **and** root-level files (as in
  the mockup, `main.go` appears as a row).
- The project index lists **all packages flat** (one row per directory containing covered files),
  sorted by path, like Istanbul's directory list. No nested tree in v1.
- All links are relative so the directory can be served from any sub-path.

### 5.6 Pages

Common header: breadcrumb title (`All files / internal/store db.go`), the three metric summaries
(`78.38% Statements 1962/2503`), a full-width status bar colored by statement coverage, footer
`Code coverage generated by gostanbul <version> at <time>` plus `<branch> @ <short sha>` when
available (from `GITHUB_REF_NAME`/`GITHUB_SHA`, else `git`, else omitted silently).

**Index / package page**: filter input (case-insensitive substring on the name column), a table with
columns `File | bar | Statements % | x/y | Functions % | x/y | Lines % | x/y`; every column header
sortable (click toggles asc/desc; default by name). Rows colored by watermarks. Without JS the table
renders sorted by name and fully usable.

**File page**:
- Gutter: line number (anchor `#L<n>`, clickable to update URL), hit count (`12x`, `0x`, blank for
  non-code lines).
- Line background: red uncovered, yellow partial, none for covered/non-code; gutter count cell
  green-tinted when covered.
- Inline: within partial lines, the column ranges of count=0 blocks get a red highlight (Istanbul's
  `cstat-no` equivalent). Must compose with chroma token spans (split tokens at range boundaries).
- Functions never called: tag `not called` after the signature line.
- Syntax highlighting via chroma using CSS classes (no inline styles), style bundled into
  `gostanbul.css`.
- Keyboard: an *uncovered region* is a maximal run of consecutive uncovered/partial code lines
  (non-code lines between them don't break a run). `n`/`j` scroll to and highlight the next region,
  `b`/`p`/`k` previous; wraps around.
- Opening `#L44` scrolls to and highlights line 44.

**`-no-source`**: file pages are still generated but contain the summary and a function table
(`Function | Line | Statements % | x/y | called`) instead of code. No source text appears anywhere
in the output.

### 5.7 `summary.json`

```json
{
  "schemaVersion": 1,
  "generator": "gostanbul vX.Y.Z",
  "generatedAt": "RFC3339",
  "module": "github.com/x/proj",
  "mode": "set|count|atomic",
  "git": {"branch": "...", "commit": "..."},
  "total": {"statements": {"covered": 0, "total": 0, "pct": 0.0}, "functions": {...}, "lines": {...}},
  "skipped": ["path/to/parser.y"],
  "packages": [{"path": "internal/store", "total": {...},
                "files": [{"path": "internal/store/db.go", "total": {...}}]}]
}
```

`pct` is the unrounded float; `git` omitted when unknown.

### 5.8 Docs & CI

- `README.md`: install, quick start (`go test -coverprofile=coverage.out ./... && gostanbul`),
  flags, metric definitions (short), the Istanbul disclaimer, and a warning that gh-pages sites are
  public — use `-no-source` for private code.
- `docs/examples/github-pages.yml`: workflow that runs tests, generates the report, and deploys with
  `actions/upload-pages-artifact` + `actions/deploy-pages`.
- Mockups kept in `docs/mockups/`.

## 6. Verification

- Golden test module(s) under `testdata/` with known coverage, covering: multi-line blocks,
  single-line `if err != nil { return err }` (partial line), closures, methods, empty functions,
  comments inside blocks, generated `_test` binaries merged from two profiles, a root package.
- Test against the real tools (run them in the test):
  - project total statement % equals `go test -cover`'s printed percentage (1 decimal) and
    gostanbul's own counts recomputed straight from the profile (exact);
  - for testdata **without** package-level closures, total and per-function statement % equal
    `go tool cover -func` output (1 decimal), skipping functions whose `numStmt` sum is 0 (cover
    prints `0.0%` for those regardless of execution);
  - these comparisons run without `-exclude`.
- Test that `if err != nil {` with an unexecuted body yields: condition line covered, body lines
  uncovered, closing `}` non-code; and that a one-line `if … { return … }` is partial.
- Unit tests for merging, line-state computation, percent formatting, path resolution.
- Golden HTML snapshot tests for at least one file page and index page (with timestamp/git injected).
- Dogfood: run gostanbul on its own coverage in CI.

## 7. Calls made by the designer (not explicitly confirmed by the author)

- Statements denominator = all blocks (`go test -cover` semantics), not `-func`'s FuncDecl-only sum.
- Brace/colon punctuation doesn't make a line "code" (matches mockup); signature line takes the
  function entry count.
- Overlapping merged blocks / stale source → hard error.
- Non-`.go` / missing files → warning + skipped + excluded from totals.
- External-module files under `_ext/`.
- `-exclude` lowers totals.
- Empty functions count in Functions.
- Defaults: watermarks 50/80, output `coverage/`, input `coverage.out`.
- No dark theme, no tree view in v1.

## 8. Left to the builder

- Package layout inside the repo (suggestion: `main.go` + `internal/{profile,analyze,report}`).
- Exact CSS beyond matching mockup v2 option A; chroma style choice (light, close to mockup).
- How chroma token spans are split for inline ranges.
- Release mechanics (tags, goreleaser) — not needed for v1.
- Sensible error messages and logging verbosity.
