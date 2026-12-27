package measured

import "path/filepath"

// Source is one file in scope.
type Source struct {
	Rel  string // slash path relative to the root: the findings' File
	Abs  string // where to read it (a temporary tree for the ratchet's base)
	Mod  string // slash path relative to the project, for import resolution
	Test bool
}

// Index finds the files of one run by path.
type Index struct {
	byAbs map[string]*Source
	byRel map[string]*Source
	list  []Source
}

// NewIndex indexes files by their resolved absolute and relative paths.
func NewIndex(files []Source) *Index {
	s := &Index{byAbs: map[string]*Source{}, byRel: map[string]*Source{}, list: files}
	for i := range files {
		s.byAbs[resolved(files[i].Abs)] = &files[i]
		s.byRel[files[i].Rel] = &files[i]
	}
	return s
}

func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// All are the files, in the order given.
func (s *Index) All() []Source { return s.list }

// ByRel is the file at rel, or nil.
func (s *Index) ByRel(rel string) *Source { return s.byRel[rel] }

// Lookup finds a file a tool named, relative to dir when not absolute.
func (s *Index) Lookup(dir, name string) *Source {
	if !filepath.IsAbs(name) {
		name = filepath.Join(dir, name)
	}
	return s.byAbs[resolved(name)]
}

// Paths are the absolute paths of the files keep accepts.
func (s *Index) Paths(keep func(*Source) bool) []string {
	var out []string
	for i := range s.list {
		if keep(&s.list[i]) {
			out = append(out, s.list[i].Abs)
		}
	}
	return out
}

// UnderAny reports whether the root-relative file is one of the PATH
// arguments or lies under one; with no arguments every file is.
func UnderAny(root string, paths []string, rel string) bool {
	if len(paths) == 0 {
		return true
	}
	for _, p := range paths {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		dir := SlashRel(root, p)
		if dir == "." || rel == dir || len(rel) > len(dir) && rel[:len(dir)+1] == dir+"/" {
			return true
		}
	}
	return false
}

// SlashRel is abs relative to base as a slash path, or abs itself.
func SlashRel(base, abs string) string {
	rel, err := filepath.Rel(base, abs)
	if err != nil {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(rel)
}
