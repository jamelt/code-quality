package source

import (
	"go/ast"
	"go/token"
	"strings"
)

// Method is a top-level method of a file.
type Method struct {
	Form string // the Func form, "(*T).name"
	Recv string // the receiver type name, without the pointer
}

// File

// FuncAt names the top-level function that contains line, or "" when the
// line is outside every function.
func (f *File) FuncAt(line int) string {
	return f.FuncIn(line, line)
}

// FuncIn names the first top-level function overlapping lines from..to.
func (f *File) FuncIn(from, to int) string {
	for _, fn := range f.Funcs {
		if fn.Line <= to && fn.End >= from {
			return fn.Name
		}
	}
	return ""
}

// StartsLine reports whether only whitespace precedes pos on its line, so a
// comment there is not an end-of-line remark about code.
func (f *File) StartsLine(pos token.Pos) bool {
	off := f.Fset.Position(pos).Offset
	for i := off - 1; i >= 0 && i < len(f.Src); i-- {
		switch f.Src[i] {
		case '\n':
			return true
		case ' ', '\t':
			continue
		}
		return false
	}
	return true
}

// Line is the line number of pos.
func (f *File) Line(pos token.Pos) int {
	return f.Fset.Position(pos).Line
}

// Methods are the file's methods, in declaration order.
func (f *File) Methods() []Method {
	var out []Method
	for _, d := range f.AST.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
			continue
		}
		out = append(out, Method{
			Form: FuncName(fn),
			Recv: strings.TrimPrefix(recvType(fn.Recv.List[0].Type), "*"),
		})
	}
	return out
}

// Types are the names of the types the file declares.
func (f *File) Types() map[string]bool {
	out := map[string]bool{}
	for _, d := range f.AST.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			if ts, ok := spec.(*ast.TypeSpec); ok {
				out[ts.Name.Name] = true
			}
		}
	}
	return out
}

func funcs(fset *token.FileSet, f *ast.File) []Func {
	var out []Func
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		out = append(out, Func{
			Name: FuncName(fn),
			Line: fset.Position(fn.Pos()).Line,
			End:  fset.Position(fn.End()).Line,
		})
	}
	return out
}

// FuncName is "Name" for functions and "(*T).Name" or "(T).Name" for methods,
// the form gocognit and gocyclo print.
func FuncName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	return "(" + recvType(fn.Recv.List[0].Type) + ")." + fn.Name.Name
}

func recvType(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return "*" + recvType(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return recvType(t.X)
	case *ast.IndexListExpr:
		return recvType(t.X)
	case *ast.ParenExpr:
		return recvType(t.X)
	}
	return "?"
}
