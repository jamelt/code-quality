package rules

import (
	"go/ast"
	"go/scanner"
	"go/token"
	"strings"

	"codequality/base"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// fileSize reports files with more than r.Lines lines of code (blank and
// comment-only lines left out): Clean Code's files of a few hundred lines.
func fileSize(f *source.File, r *config.Rule) []model.Finding {
	n := linesOfCode(f)
	if n <= r.Lines {
		return nil
	}
	return []model.Finding{{Rule: model.RuleFileSize, File: f.Rel, Package: f.Dir, Line: 1, Value: n, Limit: r.Lines,
		Message: base.FileSizeMessage(n, r.Lines)}}
}

// linesOfCode counts the lines holding a token other than a comment.
func linesOfCode(f *source.File) int {
	var s scanner.Scanner
	file := token.NewFileSet().AddFile(f.Rel, -1, len(f.Src))
	s.Init(file, f.Src, nil, 0)
	lines := map[int]bool{}
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue // an inserted semicolon, not code
		}
		first := file.Line(pos)
		for l := first; l <= first+strings.Count(lit, "\n"); l++ {
			lines[l] = true
		}
	}
	return len(lines)
}

// TypeSize reports types with more than r.MaxMethods methods in their
// package: a type that large has more than one responsibility.
func TypeSize(files []*source.File, r *config.Rule) []model.Finding {
	if !r.Enabled {
		return nil
	}
	var out []model.Finding
	for _, pkg := range byPackage(files, r) {
		out = append(out, packageTypeSizes(pkg, r.MaxMethods)...)
	}
	base.Sort(out)
	return out
}

func packageTypeSizes(files []*source.File, limit int) []model.Finding {
	methods := methodCounts(files)
	var out []model.Finding
	for _, f := range files {
		for _, ts := range typeSpecs(f) {
			if n := methods[ts.Name.Name]; n > limit {
				fd := newFinding(f, model.Finding{Rule: model.RuleTypeSize, Line: f.Line(ts.Pos()), Value: n, Limit: limit,
					Message: base.TypeSizeMessage(n, limit)})
				fd.Func = ts.Name.Name
				out = append(out, fd)
			}
		}
	}
	return out
}

// methodCounts maps the package's receiver types to their number of methods.
func methodCounts(files []*source.File) map[string]int {
	out := map[string]int{}
	for _, f := range files {
		for _, d := range f.AST.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && receiverType(fn) != "" {
				out[receiverType(fn)]++
			}
		}
	}
	return out
}

func typeSpecs(f *source.File) []*ast.TypeSpec {
	var out []*ast.TypeSpec
	for _, d := range f.AST.Decls {
		if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.TYPE {
			for _, s := range gd.Specs {
				out = append(out, s.(*ast.TypeSpec))
			}
		}
	}
	return out
}
