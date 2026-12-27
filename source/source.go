// Package source finds the Go files in scope and parses them in parallel.
package source

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/pkg/errors"
)

// File is one parsed Go file.
type File struct {
	Abs    string // absolute path on disk
	Rel    string // slash path relative to the root
	Dir    string // slash directory of Rel, the report's "package"
	IsTest bool
	Fset   *token.FileSet
	AST    *ast.File
	Src    []byte
	Funcs  []Func
}

// Func is a top-level function or method and the lines it spans.
type Func struct {
	Name      string
	Line, End int
}

// Filter decides whether a root-relative path is out of scope.
type Filter func(rel string) bool

// Find lists the .go files under the given paths (files or directories),
// skipping hidden and underscore directories and anything excluded.
func Find(root string, paths []string, excluded Filter) ([]string, error) {
	seen := map[string]bool{}
	w := walker{root: root, excluded: excluded, seen: seen}
	for _, p := range paths {
		abs, err := Resolve(p)
		if err != nil {
			return nil, err
		}
		if err := w.walk(abs); err != nil {
			return nil, err
		}
	}
	files := make([]string, 0, len(seen))
	for f := range seen {
		files = append(files, f)
	}
	sort.Strings(files)
	return files, nil
}

// walker collects the in-scope .go files under the root into seen.
type walker struct {
	root     string
	excluded Filter
	seen     map[string]bool
}

func (w walker) walk(start string) error {
	return filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return errors.Wrapf(err, "walk %s", p)
		}
		rel := Rel(w.root, p)
		if d.IsDir() {
			if p != start && skipDir(d.Name(), rel, w.excluded) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".go") && !w.excluded(rel) {
			w.seen[p] = true
		}
		return nil
	})
}

// skipDir reports whether to leave a directory out: the go tool ignores
// hidden and underscore directories, and the config may exclude it.
func skipDir(name, rel string, excluded Filter) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || excluded(rel+"/")
}

// Parse parses files on all cores.
func Parse(root string, files []string) ([]*File, error) {
	fset := token.NewFileSet()
	out := make([]*File, len(files))
	errs := make([]error, len(files))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range jobs {
				out[i], errs[i] = parseFile(fset, root, files[i])
			}
		})
	}
	for i := range files {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return firstError(out, errs)
}

func firstError(files []*File, errs []error) ([]*File, error) {
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// WithoutGenerated drops files marked "Code generated ... DO NOT EDIT".
func WithoutGenerated(files []*File) []*File {
	kept := files[:0]
	for _, f := range files {
		if !ast.IsGenerated(f.AST) {
			kept = append(kept, f)
		}
	}
	return kept
}

func parseFile(fset *token.FileSet, root, abs string) (*File, error) {
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, errors.Wrap(err, "read source")
	}
	return ParseBytes(fset, Content{Abs: abs, Rel: Rel(root, abs), Data: data})
}

// Content is one file's contents: where it is (Abs, for positions), its
// path relative to the root, and its bytes.
type Content struct {
	Abs, Rel string
	Data     []byte
}

// ParseBytes parses one file's contents; the ratchet uses it for files read
// from git.
func ParseBytes(fset *token.FileSet, c Content) (*File, error) {
	f, err := parser.ParseFile(fset, c.Abs, c.Data, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, errors.Wrapf(err, "parse %s", c.Rel)
	}
	return &File{
		Abs: c.Abs, Rel: c.Rel, Dir: path.Dir(c.Rel),
		IsTest: strings.HasSuffix(c.Rel, "_test.go"),
		Fset:   fset, AST: f, Src: c.Data, Funcs: funcs(fset, f),
	}, nil
}

// Resolve makes p absolute with symlinks evaluated, so paths compare equal
// to the ones go/packages reports.
func Resolve(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", errors.Wrap(err, "resolve path")
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", errors.Wrapf(err, "resolve %s", p)
	}
	return real, nil
}

// Rel is p relative to root as a slash path, or p itself when outside root.
func Rel(root, p string) string {
	rel, err := filepath.Rel(root, p)
	if err != nil || strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(rel)
}
