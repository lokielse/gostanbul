// Package resolve maps coverprofile file names to local source files.
package resolve

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/mod/modfile"
)

// ErrNotFound is wrapped by Resolve when the source file does not exist.
var ErrNotFound = errors.New("source file not found")

// Location is a resolved source file.
type Location struct {
	Abs      string // absolute path on disk
	Rel      string // slash path used in the report
	External bool   // outside the main module
}

// Resolver resolves profile file names relative to a module directory.
type Resolver struct {
	dir    string
	module string

	mu    sync.Mutex
	cache map[string]listResult // import path -> go list result
}

// New reads dir/go.mod and returns a Resolver for it.
func New(dir string) (*Resolver, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return nil, fmt.Errorf("reading go.mod: %w", err)
	}
	mod := modfile.ModulePath(data)
	if mod == "" {
		return nil, fmt.Errorf("no module path found in %s", filepath.Join(dir, "go.mod"))
	}
	return &Resolver{dir: dir, module: mod, cache: map[string]listResult{}}, nil
}

// Module returns the main module path.
func (r *Resolver) Module() string { return r.module }

// Resolve maps a profile file name to a local file.
func (r *Resolver) Resolve(name string) (Location, error) {
	var loc Location
	switch {
	case filepath.IsAbs(name):
		loc.Abs = name
		if rel, err := filepath.Rel(r.dir, name); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			loc.Rel = filepath.ToSlash(rel)
		} else {
			loc.Rel = "_ext/" + strings.TrimPrefix(filepath.ToSlash(name), "/")
		}
	case strings.HasPrefix(name, r.module+"/"):
		rest := strings.TrimPrefix(name, r.module+"/")
		loc.Abs = filepath.Join(r.dir, filepath.FromSlash(rest))
		loc.Rel = rest
	default:
		pkg := path.Dir(name)
		res := r.pkgDir(pkg)
		if res.err != nil {
			var ee *exec.ExitError
			if errors.As(res.err, &ee) {
				return Location{}, fmt.Errorf("%s: %w: go list %s: %s", name, ErrNotFound, pkg, res.stderr)
			}
			return Location{}, fmt.Errorf("%s: go list %s: %w", name, pkg, res.err)
		}
		pkgDir := res.dir
		loc.Abs = filepath.Join(pkgDir, path.Base(name))
		loc.Rel = "_ext/" + name
		loc.External = true
	}
	if st, err := os.Stat(loc.Abs); err != nil || st.IsDir() {
		return Location{}, fmt.Errorf("%s: %w", name, ErrNotFound)
	}
	return loc, nil
}

type listResult struct {
	dir    string
	stderr string
	err    error
}

func (r *Resolver) pkgDir(importPath string) listResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	if res, ok := r.cache[importPath]; ok {
		return res
	}
	cmd := exec.Command("go", "list", "-find", "-json", importPath)
	cmd.Dir = r.dir
	out, err := cmd.Output()
	var res listResult
	if err != nil {
		res.err = err
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			res.stderr = strings.TrimSpace(string(ee.Stderr))
		}
	} else {
		var p struct{ Dir string }
		if jerr := json.Unmarshal(out, &p); jerr != nil {
			res.err = fmt.Errorf("decoding go list output: %w", jerr)
		} else {
			res.dir = p.Dir
		}
	}
	r.cache[importPath] = res
	return res
}
