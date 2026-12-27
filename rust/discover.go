package rust

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pkg/errors"

	"codequality/config"
	"codequality/measured"
)

// Find lists eligible Rust files without starting the helper or Cargo.
func Find(cfg *config.Config, root string) ([]measured.Source, error) {
	var files []measured.Source
	err := filepath.WalkDir(root, func(abs string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := measured.SlashRel(root, abs)
		if entry.IsDir() {
			if rel != "." && rustOutput(cfg, abs, rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() && strings.HasSuffix(rel, ".rs") &&
			!strings.HasPrefix(entry.Name(), ".") && !cfg.Excluded(rel) && !cfg.Rust.Excluded(rel) {
			files = append(files, measured.Source{Abs: abs, Rel: rel, Test: cfg.Rust.IsTest(rel)})
		}
		return nil
	})
	return files, errors.Wrap(err, "find Rust files")
}

func rustOutput(cfg *config.Config, abs, rel string) bool {
	if strings.HasPrefix(filepath.Base(abs), ".") || cfg.Excluded(rel+"/") || cfg.Rust.Excluded(rel+"/") {
		return true
	}
	if filepath.Base(abs) != "target" {
		return false
	}
	info, err := os.Lstat(filepath.Join(filepath.Dir(abs), "Cargo.toml"))
	return err == nil && info.Mode().IsRegular()
}
