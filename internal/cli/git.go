package cli

import (
	"os/exec"
	"strings"

	"github.com/lokielse/gostanbul/internal/report"
)

// detectGit returns the branch and commit the report is generated from:
// GitHub Actions variables when set, otherwise git in dir. Failures yield
// empty fields silently.
func detectGit(dir string, getenv func(string) string) report.GitInfo {
	var g report.GitInfo
	g.Branch = getenv("GITHUB_HEAD_REF")
	if g.Branch == "" {
		g.Branch = getenv("GITHUB_REF_NAME")
	}
	g.Commit = getenv("GITHUB_SHA")
	if g.Branch == "" {
		if b := gitOutput(dir, "rev-parse", "--abbrev-ref", "HEAD"); b != "HEAD" { // "HEAD" when detached
			g.Branch = b
		}
	}
	if g.Commit == "" {
		g.Commit = gitOutput(dir, "rev-parse", "HEAD")
	}
	return g
}

func gitOutput(dir string, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
