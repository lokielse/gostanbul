<div align="center">

# gostanbul

**Go test coverage reports you actually want to read.**

Turn `go test -coverprofile` output into an **Istanbul-style HTML coverage report**:
a sortable summary of every package, per-line hit counts, partially covered lines,
and keyboard jumps to the next untested block. One static folder, fully offline,
ready for GitHub Pages.

[![Release](https://img.shields.io/github/v/release/lokielse/gostanbul?color=00ADD8)](https://github.com/lokielse/gostanbul/releases/latest)
[![Go Reference](https://pkg.go.dev/badge/github.com/lokielse/gostanbul.svg)](https://pkg.go.dev/github.com/lokielse/gostanbul)
![Go 1.26+](https://img.shields.io/github/go-mod/go-version/lokielse/gostanbul?logo=go&logoColor=white)
[![CI](https://github.com/lokielse/gostanbul/actions/workflows/ci.yml/badge.svg)](https://github.com/lokielse/gostanbul/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

**[Live demo](https://lokielse.github.io/gostanbul/)** — gostanbul's own coverage, rebuilt on every push ·
**[Example project](https://github.com/lokielse/gostanbul-example)** — unit + integration coverage of a Go service, merged

<img src="docs/images/report-index.png" width="820" alt="gostanbul coverage report index: statements, functions and lines per Go package, with colored coverage bars">

</div>

## Why gostanbul?

`go tool cover -html` shows one file at a time, picked from a drop-down. There is no
overview, no per-package numbers, no function counts, no way to jump to the gaps. JavaScript
developers have had better for a decade with Istanbul's HTML report: you open it, see which
directory is red, click down to the file and press `n` until you've seen every untested line.

gostanbul brings that report to Go:

- **See the whole project at once.** Statements, functions and lines for every package, colored by threshold, sortable and filterable.
- **Find the gaps fast.** Unexecuted lines are red, half-executed lines are yellow with the skipped code highlighted, and uncalled functions are tagged. `n` / `j` jumps to the next uncovered block.
- **Trust the numbers.** Statement coverage is exactly what `go test -cover` prints; the test suite checks it against the real Go tools.
- **Publish anywhere.** Plain HTML, CSS and a little JavaScript. No CDN, no server, no account. Open it from disk or push it to GitHub Pages.

## Features

- 📊 **Project, package and file pages** with Statements / Functions / Lines, `x/y` counts and coverage bars
- 🔢 **Per-line hit counts** (`12x`, `0x`) and syntax-highlighted source
- 🟡 **Partial lines**: `if err != nil { return err }` on one line shows yellow, with the unexecuted part marked
- 🏷️ **"not called" tags** on functions no test reached
- ⌨️ **Keyboard navigation**: `n`/`j` next uncovered block, `b`/`p`/`k` previous; filter and sort the tables
- 🔗 **Stable URLs** for every file and line, e.g. `internal/store/db.go.html#L44`
- 🧩 **Merges inputs**: several `-coverprofile` files and `GOCOVERDIR` data (integration tests, `go build -cover`)
- 🙈 **`-exclude`** generated code (`*.pb.go`, `internal/mocks`) and **`-no-source`** for reports of private code
- 📦 **`summary.json`** with totals per package and file, for badges and scripts
- ✈️ **Offline and deterministic**: no network requests, byte-identical output for identical input apart from the timestamp

<img src="docs/images/report-source.png" width="820" alt="gostanbul file page: per-line hit counts, red uncovered lines, a yellow partially covered line and not-called function tags">

## Install

Requires **Go 1.26** or newer.

```sh
go install github.com/lokielse/gostanbul@latest
```

Or run it without installing: `go run github.com/lokielse/gostanbul@latest`.
Prebuilt binaries for Linux, macOS and Windows (amd64, arm64) are on the
[releases page](https://github.com/lokielse/gostanbul/releases/latest).

## Quick start

```sh
go test -coverprofile=coverage.out ./...
gostanbul                  # reads coverage.out, writes coverage/index.html
open coverage/index.html   # or xdg-open / start
```

More inputs:

```sh
# Include packages without tests and cross-package coverage
go test -coverpkg=./... -coverprofile=coverage.out ./...

# Merge unit tests with an integration run of a binary built with -cover
GOCOVERDIR=covdata ./my-binary-built-with-cover
gostanbul -profile coverage.out -coverdir covdata
```

### Publish to GitHub Pages

Copy [`docs/examples/github-pages.yml`](docs/examples/github-pages.yml) to
`.github/workflows/`, then set **Settings → Pages → Source** to **GitHub Actions**.
Every push to `main` publishes a fresh report, like the [live demo](https://lokielse.github.io/gostanbul/).

For a complete setup — unit tests with `-coverpkg`, an integration run of a `go build -cover`
binary, one merged report and a job summary in CI — see
**[gostanbul-example](https://github.com/lokielse/gostanbul-example)**
([live report](https://lokielse.github.io/gostanbul-example/)).

> **Pages sites are public**, even for private repositories. For private code, pass
> `-no-source`: the report keeps all numbers and a per-function table but contains no source.

## Is gostanbul right for you?

| ✅ Good fit if you… | ❌ Look elsewhere if you need… |
|---|---|
| Want to browse Go coverage by package and file | Branch coverage (Go's coverage data has none) |
| Publish coverage reports from CI to GitHub Pages | A CI gate that fails below a threshold (try go-test-coverage) |
| Hunt for untested code with the keyboard | Coverage comments on pull requests or diff coverage |
| Want a self-hosted, offline report | Coverage history and trends over time (Codecov, Coveralls) |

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

## How coverage is measured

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

All links are relative, so the directory works from disk or any sub-path.

Profile entries that are not `.go` files (for example from `//line` directives) or whose
source cannot be found are skipped with `warning: skipping ...` on stderr, excluded from
totals and listed under `skipped` in `summary.json`.

Exit codes: `0` success (low coverage is never an error), `1` runtime error (bad input, mixed
cover modes, source changed since the profile was written), `2` usage error.

## FAQ

**Why is there no Branches column like in Istanbul?**
Go's coverage data records which blocks ran, not which branches were taken, so branch
coverage can't be computed. gostanbul shows partially executed lines instead.

**Why does the total differ from `go tool cover -func`?**
`-func` only counts statements inside function declarations. gostanbul counts every
statement, like `go test -cover`, so package-level `var f = func() {…}` closures make the two
differ slightly. Per-function numbers use the same statement counts as `-func`.

**Does it work with `-coverpkg`, workspaces and generated code?**
Yes. Packages outside the main module (from `-coverpkg` or `go.work`) appear under `_ext/`.
Code generated with `//line` directives (goyacc, templ) is skipped with a warning;
use `-exclude` for other generated files.

**Does the report send data anywhere?**
No. The report loads nothing from the network, and gostanbul itself only runs the local
`go` tool (to locate packages and read `GOCOVERDIR` data) and `git` (for the branch and commit
in the footer).

**Is it related to Istanbul?**
Inspired by Istanbul, not affiliated with istanbuljs.

## Development

```sh
go vet ./...
go test ./...                                         # includes end-to-end checks against go test -cover and go tool cover -func
go test -coverprofile=coverage.out ./... && go run .  # report on gostanbul itself
```

### CI and releases

CI (`.github/workflows/ci.yml`) runs vet, tests, a self-coverage report and a GoReleaser
snapshot on every pull request. The `pages` workflow publishes the live demo from `main`.

Releases are automated with [release-please](https://github.com/googleapis/release-please),
driven by [Conventional Commits](https://www.conventionalcommits.org/) on `main`:

- `fix: …` bumps the patch version, `feat: …` the minor version, `feat!: …` (or a
  `BREAKING CHANGE:` footer) the major version. `docs:`, `ci:`, `chore:`, `refactor:` and
  `test:` don't trigger a release.
- With squash merges, the **pull request title** becomes the commit message, so write it in that form.
- release-please keeps a "chore(main): release x.y.z" pull request open with the next version
  and `CHANGELOG.md`. Merging it tags the release, and GoReleaser attaches the binaries.

## License

[MIT](LICENSE)
