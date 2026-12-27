package web

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pkg/errors"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// extensions are the front-end source files the checker reads.
var extensions = map[string]bool{".vue": true, ".ts": true, ".mts": true, ".js": true, ".mjs": true}

// jsxExtensions are the JSX source files only the project rules read: the
// built-in rules are written for Vue and TypeScript modules.
var jsxExtensions = map[string]bool{".tsx": true, ".jsx": true}

// File is one front-end source file in scope.
type File struct {
	Abs, Rel string
	Dir      string // slash directory of Rel: the report's "package"
	Project  string // root-relative project directory it belongs to
	IsTest   bool
	Src      []byte
}

// find lists the source files under paths that belong to a configured
// project, skipping hidden directories, node_modules and exclusions.
func (c *checker) find(paths []string) ([]*File, error) {
	seen := map[string]bool{}
	for _, p := range paths {
		abs, err := source.Resolve(p)
		if err != nil {
			return nil, err
		}
		if err := c.walk(abs, seen); err != nil {
			return nil, err
		}
	}
	abs := make([]string, 0, len(seen))
	for p := range seen {
		abs = append(abs, p)
	}
	sort.Strings(abs)
	return c.readAll(abs)
}

// walk adds the source files under start to seen.
func (c *checker) walk(start string, seen map[string]bool) error {
	return filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return errors.Wrapf(err, "walk %s", p)
		}
		rel := source.Rel(c.opts.Root, p)
		if d.IsDir() {
			if p != start && skipDir(d.Name(), rel, c.cfg) {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := path.Ext(rel); (extensions[ext] || jsxExtensions[ext]) && !excluded(c.cfg, rel) {
			seen[p] = true
		}
		return nil
	})
}

func skipDir(name, rel string, cfg *config.Config) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || excluded(cfg, rel+"/")
}

func excluded(cfg *config.Config, rel string) bool {
	return cfg.Excluded(rel) || cfg.Frontend.Excluded(rel)
}

func (c *checker) readAll(abs []string) ([]*File, error) {
	out := make([]*File, 0, len(abs))
	for _, p := range abs {
		rel := source.Rel(c.opts.Root, p)
		project := projectOf(c.cfg.Frontend.Projects, rel)
		if project == "" {
			continue
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return nil, errors.Wrap(err, "read source")
		}
		out = append(out, newFile(File{Abs: p, Rel: rel, Project: project, Src: src}, c.cfg))
	}
	return out, nil
}

// newFile completes f, which has its paths, project and source, with the
// fields that follow from them.
func newFile(f File, cfg *config.Config) *File {
	f.Dir = path.Dir(f.Rel)
	f.IsTest = cfg.Frontend.IsTest(f.Rel)
	return &f
}

// projectOf is the deepest configured project directory holding rel, or ""
// when none does. "." (or "./") is the repository root and holds every file;
// any other project that holds rel is deeper. A root project tested the prefix
// "./", which no repo-relative path has, so it found no files.
func projectOf(projects []string, rel string) string {
	best, depth := "", -1
	for _, p := range projects {
		p = path.Clean(p)
		d := len(p)
		if p == "." {
			d = 0
		} else if rel != p && !strings.HasPrefix(rel, p+"/") {
			continue
		}
		if d > depth {
			best, depth = p, d
		}
	}
	return best
}

// File

// LineCount is the number of lines in the file.
func (f *File) LineCount() int {
	n := bytes.Count(f.Src, []byte{'\n'})
	if len(f.Src) > 0 && f.Src[len(f.Src)-1] != '\n' {
		n++
	}
	return n
}

// checkedBy reports whether rule r runs on the file: enabled, not excluded,
// and for a test file only when the rule covers tests.
func (f *File) checkedBy(r *config.Rule) bool {
	return r.Enabled && (!f.IsTest || r.Tests) && !r.Excludes(f.Rel)
}

// reads reports whether the named rule's findings apply to the file: the rule
// checks it, including JSX only for rules that support it.
func (f *File) reads(rules *config.WebRules, name string) bool {
	r := rules.Get(name)
	return r != nil && f.checkedBy(r) && (!f.IsJSX() || name == model.RuleMagicStrings || rules.IsProject(name))
}

// IsJSX reports whether the file is a .tsx or .jsx file.
func (f *File) IsJSX() bool {
	return jsxExtensions[path.Ext(f.Rel)]
}

// builtIn are the files the built-in rules check: all but JSX files.
func builtIn(files []*File) []*File {
	var out []*File
	for _, f := range files {
		if !f.IsJSX() {
			out = append(out, f)
		}
	}
	return out
}

// IsVue reports whether the file is a single-file component.
func (f *File) IsVue() bool {
	return strings.HasSuffix(f.Rel, ".vue")
}

// projects lists the projects the files belong to, sorted.
func projects(files []*File) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		if !seen[f.Project] {
			seen[f.Project] = true
			out = append(out, f.Project)
		}
	}
	sort.Strings(out)
	return out
}

func inProject(files []*File, project string) []*File {
	var out []*File
	for _, f := range files {
		if f.Project == project {
			out = append(out, f)
		}
	}
	return out
}

func absPaths(files []*File) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Abs
	}
	return out
}

func indexByAbs(files []*File) map[string]*File {
	out := make(map[string]*File, len(files))
	for _, f := range files {
		out[f.Abs] = f
	}
	return out
}

func linesByPackage(files []*File) map[string]int {
	out := map[string]int{}
	for _, f := range files {
		out[f.Dir] += f.LineCount()
	}
	return out
}
