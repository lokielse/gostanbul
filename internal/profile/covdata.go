package profile

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// ConvertCoverDirs converts binary coverage data directories (GOCOVERDIR) to a
// text coverprofile at <tmpDir>/covdata.out and returns its path.
func ConvertCoverDirs(dirs []string, tmpDir string) (string, error) {
	out := filepath.Join(tmpDir, "covdata.out")
	cmd := exec.Command("go", "tool", "covdata", "textfmt", "-i="+strings.Join(dirs, ","), "-o", out)
	if b, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go tool covdata textfmt: %w\n%s", err, b)
	}
	return out, nil
}
