package base

import (
	"os"
	"path/filepath"

	"github.com/pkg/errors"
)

// ExternalExecutable resolves a tool and verifies that it is executable and
// outside the repository being checked.
func ExternalExecutable(root, executable string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(executable) {
		return "", errors.Errorf("tool path must be absolute: %s", executable)
	}
	realExe, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(realRoot, realExe)
	if err != nil {
		return "", err
	}
	if filepath.IsLocal(rel) {
		return "", errors.Errorf("tool must be installed outside the checked repository: %s", executable)
	}
	info, err := os.Stat(realExe)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", errors.Errorf("tool is not executable: %s", executable)
	}
	return realExe, nil
}
