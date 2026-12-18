# gostanbul

Render Go coverprofiles as an offline, Istanbul-style static HTML report with `summary.json`.

Inspired by Istanbul, not affiliated with istanbuljs.

> **Warning:** GitHub Pages sites are public, even when the repository is private. If you
> publish a report of private code, pass `-no-source` so the report contains no source.

## Install

Requires Go 1.26 or newer.

```sh
go install github.com/lokielse/gostanbul@latest
```

The repository is private, so set `GOPRIVATE=github.com/lokielse/*` and make sure git can
authenticate to it.

## Quick start

```sh
go test -coverprofile=coverage.out ./...
gostanbul            # reads coverage.out, writes ./coverage/index.html
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-profile path` | `coverage.out` | Coverprofile to read; repeatable |
| `-coverdir dir` | | Read a `GOCOVERDIR` (via `go tool covdata textfmt`); repeatable |
| `-o dir` | `coverage` | Output directory |
| `-title string` | module path | Report title |
| `-no-source` | off | Omit source code from the report |
| `-watermarks lo,hi` | `50,80` | Coloring thresholds in percent |
| `-exclude glob` | | Exclude files by glob (see below); repeatable |
| `-version` | | Print the version and exit |

`-profile` and `-coverdir` can be combined; all inputs are merged (they must use the same
cover mode). The output directory is created if missing. Files gostanbul does not generate
(for example `.git/` or `CNAME` in a gh-pages checkout) are left alone.

### `-exclude` patterns

Each pattern is a `path.Match` glob matched against the module-relative file path
(`**` is not supported).

- `-exclude 'internal/gen/*.go'`: a glob on the full relative path.
- `-exclude '*.pb.go'`: a pattern without `/` is also matched against the file name, so it
  applies at any depth (`zz_generated*.go` works the same way).
- `-exclude internal/mocks` or `-exclude 'internal/*/testutil'`: a pattern that matches a
  directory excludes every file beneath it.

A pattern that excludes nothing prints `warning: -exclude pattern "..." matched no files`
on stderr (the exit code is unchanged).

## Metrics

- **Statements**: covered statements / all statements, the same number `go test -cover` prints.
- **Lines**: code lines executed / code lines. Partially covered lines count as executed but
  are flagged in yellow. Blank, comment-only and brace-only lines are not code lines.
- **Functions**: top-level function and method declarations called / declared. Closures are
  attributed to their enclosing function.

Percentages are truncated to two decimals (99.999% never shows as 100%). A metric with no
items shows `-`. Cells are red below `lo`, yellow from `lo` up to `hi`, green at `hi` and above.

## Output

```
coverage/
  index.html               project page: packages (and root-level files)
  <pkg>/index.html         package page: files
  <pkg>/<file>.go.html     file page with highlighted source
  assets/                  CSS and JS (no external requests)
  summary.json             machine-readable totals, per package and file
```

All links are relative, so the directory works from `file://` or any sub-path.

Profile entries that are not `.go` files (for example from `//line` directives) or whose
source cannot be found are skipped with `warning: skipping ...` on stderr, excluded from
totals and listed under `skipped` in `summary.json`.

## Exit codes

- `0`: success (low coverage is never an error)
- `1`: runtime error (bad input, mixed cover modes, source changed since the profile, ...)
- `2`: usage error

## Keyboard

On file pages: `n` or `j` jumps to the next uncovered block; `b`, `p` or `k` to the previous.

## CI

See [docs/examples/github-pages.yml](docs/examples/github-pages.yml) for a workflow that
publishes the report to GitHub Pages.
