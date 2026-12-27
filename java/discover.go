package java

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pkg/errors"

	"codequality/config"
	"codequality/measured"
)

// buildOutputs are the directories a build tool writes, and the files that
// show the tool builds beside them. A package of the same name has none.
var buildOutputs = map[string][]string{
	"target": {"pom.xml"},
	"build":  gradleFiles,
	"out":    gradleFiles,
}

var gradleFiles = []string{"build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"}

// Find lists the repository's Java files in scope.
func Find(cfg *config.Config, root string) ([]measured.Source, error) {
	var out []measured.Source
	err := filepath.WalkDir(root, func(abs string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := measured.SlashRel(root, abs)
		if d.IsDir() {
			if abs != root && skippedDir(cfg, abs, rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, ".java") && !cfg.Excluded(rel) && !cfg.Java.Excluded(rel) && isSource(abs, d) {
			out = append(out, measured.Source{Rel: rel, Abs: abs, Test: cfg.Java.IsTest(rel)})
		}
		return nil
	})
	return out, errors.Wrap(err, "find java files")
}

// isSource reports whether an entry is a source file to read: not hidden
// (editors and archivers leave such files beside the real one), and a file,
// or a link to one.
func isSource(abs string, d fs.DirEntry) bool {
	if strings.HasPrefix(d.Name(), ".") {
		return false
	}
	if d.Type().IsRegular() {
		return true
	}
	info, err := os.Stat(abs)
	return err == nil && info.Mode().IsRegular()
}

// skippedDir reports whether a directory holds no code to check: hidden,
// excluded by the settings, or a build tool's output.
func skippedDir(cfg *config.Config, abs, rel string) bool {
	name := filepath.Base(abs)
	if strings.HasPrefix(name, ".") || cfg.Excluded(rel+"/") || cfg.Java.Excluded(rel+"/") {
		return true
	}
	for _, build := range buildOutputs[name] {
		if _, err := os.Stat(filepath.Join(filepath.Dir(abs), build)); err == nil {
			return true
		}
	}
	return false
}
