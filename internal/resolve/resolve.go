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
	cache map[string]string // import path -> directory ("" if unknown)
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
	return &Resolver{dir: dir, module: mod, cache: map[string]string{}}, nil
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
		pkgDir, err := r.pkgDir(path.Dir(name))
		if err != nil || pkgDir == "" {
			return Location{}, fmt.Errorf("%s: %w", name, ErrNotFound)
		}
		loc.Abs = filepath.Join(pkgDir, path.Base(name))
		loc.Rel = "_ext/" + name
		loc.External = true
	}
	if st, err := os.Stat(loc.Abs); err != nil || st.IsDir() {
		return Location{}, fmt.Errorf("%s: %w", name, ErrNotFound)
	}
	return loc, nil
}

func (r *Resolver) pkgDir(importPath string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d, ok := r.cache[importPath]; ok {
		return d, nil
	}
	cmd := exec.Command("go", "list", "-find", "-json", importPath)
	cmd.Dir = r.dir
	out, err := cmd.Output()
	d := ""
	if err == nil {
		var p struct{ Dir string }
		if jerr := json.Unmarshal(out, &p); jerr == nil {
			d = p.Dir
		}
	}
	r.cache[importPath] = d
	return d, err
}
