// Package shell checks bash and sh scripts. Size, nesting and complexity are
// measured on the syntax tree of mvdan.cc/sh (the parser behind shfmt);
// bugs come from ShellCheck, formatting from shfmt's printer and duplication
// from jscpd.
package shell

import (
	"bufio"
	"bytes"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pkg/errors"
	"mvdan.cc/sh/v3/syntax"

	"codequality/source"
)

// topLevel names the statements outside any function.
const topLevel = "(top level)"

// skipDirs are never searched for scripts.
var skipDirs = map[string]bool{".git": true, "node_modules": true, "vendor": true}

// Script is one parsed shell file.
type Script struct {
	Rel   string // slash path relative to the root
	Dir   string // directory of Rel, the script's "package"
	Src   []byte
	AST   *syntax.File
	Lines int // non-blank lines
	Funcs []Func
}

// Func is a function, or the top-level statements as one pseudo-function.
type Func struct {
	Name      string
	Line, End int
	Stmts     []*syntax.Stmt
}

// Find lists the shell scripts under paths (files or directories, relative
// to the working directory), as sorted slash paths relative to root,
// leaving out what excluded reports true for.
func Find(root string, paths []string, excluded func(rel string) bool) ([]string, error) {
	sc := &scriptSearch{root: root, excluded: excluded, seen: map[string]bool{}}
	for _, p := range paths {
		start, err := source.Resolve(p)
		if err != nil {
			return nil, err
		}
		if err := sc.walk(start); err != nil {
			return nil, err
		}
	}
	return slices.Sorted(maps.Keys(sc.seen)), nil
}

// scriptSearch collects the scripts under root, as slash paths relative to
// it, leaving out what excluded reports true for.
type scriptSearch struct {
	root     string
	excluded func(rel string) bool
	seen     map[string]bool
}

// walk adds the scripts under start, a file or directory.
func (sc *scriptSearch) walk(start string) error {
	return filepath.WalkDir(start, func(abs string, d fs.DirEntry, err error) error {
		if err != nil {
			return errors.Wrapf(err, "walk %s", abs)
		}
		rel := source.Rel(sc.root, abs)
		if d.IsDir() {
			if abs != start && (skipDirs[d.Name()] || sc.excluded(rel+"/")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || sc.excluded(rel) {
			return nil
		}
		return noteScript(sc.seen, rel, abs)
	})
}

// noteScript records abs under rel in seen when it is a script. An unreadable
// file is an error naming the file, never a silent skip.
func noteScript(seen map[string]bool, rel, abs string) error {
	is, err := isScript(abs)
	if err != nil {
		return err
	}
	if is {
		seen[rel] = true
	}
	return nil
}

// isScript reports whether the file is shell, by extension or shebang. It
// errors when it cannot read the file, so discovery never silently skips a
// script it could not examine.
func isScript(abs string) (bool, error) {
	switch filepath.Ext(abs) {
	case ".sh", ".bash", ".bats":
		return true, nil
	case "":
		line, err := firstLine(abs)
		if err != nil {
			return false, err
		}
		return shellShebang(line), nil
	}
	return false, nil
}

// firstLine reads the file's first line for the shebang check. Reaching the
// end of a file with no newline is not an error.
func firstLine(abs string) (string, error) {
	f, err := os.Open(abs)
	if err != nil {
		return "", errors.Wrapf(err, "read first line of %s", abs)
	}
	defer f.Close()
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", errors.Wrapf(err, "read first line of %s", abs)
	}
	return line, nil
}

func shellShebang(line string) bool {
	if !strings.HasPrefix(line, "#!") {
		return false
	}
	fields := strings.Fields(strings.TrimPrefix(line, "#!"))
	if len(fields) == 0 {
		return false
	}
	name := path.Base(fields[0])
	if name == "env" && len(fields) > 1 {
		name = fields[1]
	}
	return name == "bash" || name == "sh" || name == "dash"
}

// Parse reads and parses the script at rel under root.
func Parse(root, rel string) (*Script, error) {
	src, err := os.ReadFile(absPath(root, rel))
	if err != nil {
		return nil, errors.Wrap(err, "read script")
	}
	return ParseBytes(rel, src)
}

// absPath is the script's path on disk: rel as-is when it is absolute, else
// resolved against root. The go and web checkers read their targets the same
// way: source.Find and web.find resolve each target to an absolute path
// (source/source.go:46, web/files.go:35) and read it directly
// (source/source.go:130, web/files.go:86), never joining it onto the root.
func absPath(root, rel string) string {
	if filepath.IsAbs(rel) {
		return rel
	}
	return filepath.Join(root, filepath.FromSlash(rel))
}

// ParseBytes parses src as the script at rel, such as its version at a
// ratchet's merge base.
func ParseBytes(rel string, src []byte) (*Script, error) {
	p := syntax.NewParser(syntax.KeepComments(true), syntax.Variant(variant(rel, src)))
	file, err := p.Parse(bytes.NewReader(src), rel)
	if err != nil {
		return nil, errors.Wrap(err, "parse script")
	}
	s := &Script{Rel: rel, Dir: path.Dir(rel), Src: src, AST: file, Lines: nonBlank(src)}
	s.Funcs = funcs(file)
	return s, nil
}

func variant(rel string, src []byte) syntax.LangVariant {
	if strings.HasSuffix(rel, ".bats") {
		return syntax.LangBats
	}
	line, _, _ := bytes.Cut(src, []byte("\n"))
	if fields := strings.Fields(string(line)); len(fields) > 0 && path.Base(fields[len(fields)-1]) == "sh" {
		return syntax.LangPOSIX
	}
	return syntax.LangBash
}

func nonBlank(src []byte) int {
	n := 0
	for line := range bytes.Lines(src) {
		if len(bytes.TrimSpace(line)) > 0 {
			n++
		}
	}
	return n
}

// funcs lists every function declaration, then the top-level statements.
func funcs(file *syntax.File) []Func {
	var out []Func
	syntax.Walk(file, func(n syntax.Node) bool {
		if fd, ok := n.(*syntax.FuncDecl); ok && fd.Name != nil {
			out = append(out, Func{
				Name: fd.Name.Value, Line: int(fd.Pos().Line()), End: int(fd.End().Line()),
				Stmts: bodyStmts(fd.Body),
			})
		}
		return true
	})
	var top []*syntax.Stmt
	for _, st := range file.Stmts {
		if _, ok := st.Cmd.(*syntax.FuncDecl); !ok {
			top = append(top, st)
		}
	}
	if len(top) > 0 {
		out = append(out, Func{Name: topLevel, Line: int(top[0].Pos().Line()), End: int(top[len(top)-1].End().Line()), Stmts: top})
	}
	return out
}

// bodyStmts unwraps a function body: f() { ...; } or f() ( ...; ).
func bodyStmts(body *syntax.Stmt) []*syntax.Stmt {
	switch c := body.Cmd.(type) {
	case *syntax.Block:
		return c.Stmts
	case *syntax.Subshell:
		return c.Stmts
	}
	return []*syntax.Stmt{body}
}

// FuncAt names the innermost function holding line, or the top level.
func (s *Script) FuncAt(line int) string {
	name, size := topLevel, -1
	for _, f := range s.Funcs {
		if f.holds(line) && (size < 0 || f.End-f.Line < size) {
			name, size = f.Name, f.End-f.Line
		}
	}
	return name
}

// holds reports whether a declared function (not the top level) spans line.
func (f Func) holds(line int) bool {
	return f.Name != topLevel && line >= f.Line && line <= f.End
}
