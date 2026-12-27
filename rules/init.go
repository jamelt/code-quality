package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

var riskyInitCalls = map[string][]string{
	"flag": {"Parse"},
	"log":  {"Fatal", "Fatalf", "Fatalln"},
	"os": {
		"Exit", "Getenv", "LookupEnv", "Environ", "ExpandEnv", "Setenv", "Unsetenv", "Clearenv",
		"Getwd", "Chdir", "Open", "OpenFile", "ReadFile", "ReadDir", "WriteFile", "Create", "CreateTemp",
		"Stat", "Lstat", "Readlink", "Mkdir", "MkdirAll", "MkdirTemp", "Remove", "RemoveAll", "Rename",
	},
	"io/ioutil":     {"ReadFile", "ReadDir", "WriteFile", "TempFile", "TempDir"},
	"path/filepath": {"Glob", "Walk", "WalkDir"},
	"net": {
		"Dial", "DialTimeout", "DialIP", "DialTCP", "DialUDP", "DialUnix",
		"Listen", "ListenPacket", "ListenIP", "ListenTCP", "ListenUDP", "ListenUnix", "ListenUnixgram",
		"LookupAddr", "LookupCNAME", "LookupHost", "LookupIP", "LookupMX", "LookupNS", "LookupPort",
		"LookupSRV", "LookupTXT",
	},
	"crypto/tls": {"Dial", "DialWithDialer", "Listen"},
	"net/http":   {"Get", "Head", "Post", "PostForm", "ListenAndServe", "ListenAndServeTLS"},
}

// initOperations reports risky work done implicitly when a package loads.
func initOperations(f *source.File, _ *config.Rule) []model.Finding {
	if !slices.ContainsFunc(f.AST.Decls, isInit) {
		return nil
	}
	// Resolve local bindings only in files with an init. The normal parse
	// skips that work. A local binding can shadow an import inside init.
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, f.Abs, f.Src, 0)
	var calls map[string]string
	if err == nil {
		calls = importedInitCalls(file)
	} else {
		file, fset = f.AST, f.Fset // still recognize go statements
	}
	check := initCheck{file: f, fset: fset, calls: calls}
	var out []model.Finding
	for _, decl := range file.Decls {
		if isInit(decl) {
			out = append(out, check.scan(decl.(*ast.FuncDecl).Body)...)
		}
	}
	return out
}

func isInit(decl ast.Decl) bool {
	fn, ok := decl.(*ast.FuncDecl)
	return ok && fn.Name.Name == "init" && fn.Recv == nil && fn.Body != nil &&
		fn.Type.Params.NumFields() == 0 && fn.Type.Results.NumFields() == 0 && fn.Type.TypeParams.NumFields() == 0
}

// importedInitCalls maps names visible in the file to their canonical symbols.
func importedInitCalls(file *ast.File) map[string]string {
	calls := make(map[string]string)
	for _, spec := range file.Imports {
		pkg := importPath(spec)
		prefix := path.Base(pkg) + "."
		if spec.Name != nil {
			switch spec.Name.Name {
			case "_":
				continue
			case ".":
				prefix = ""
			default:
				prefix = spec.Name.Name + "."
			}
		}
		for _, name := range riskyInitCalls[pkg] {
			calls[prefix+name] = pkg + "." + name
		}
	}
	return calls
}

type initCheck struct {
	file  *source.File
	fset  *token.FileSet
	calls map[string]string
}

func (c initCheck) scan(body *ast.BlockStmt) []model.Finding {
	var out []model.Finding
	add := func(n ast.Node, operation, message string) {
		out = append(out, model.Finding{Rule: model.RuleInit, File: c.file.Rel, Package: c.file.Dir, Func: "init",
			Line: c.fset.Position(n.Pos()).Line, EndLine: c.fset.Position(n.End()).Line,
			Value: 1, KeyDetail: operation, Message: message + " in init. Move it to explicit startup."})
	}
	ast.PreorderStack(body, nil, func(n ast.Node, stack []ast.Node) bool {
		switch n := n.(type) {
		case *ast.GoStmt:
			add(n, "go", "starts a goroutine")
		case *ast.CallExpr:
			if name := initCallName(n.Fun, c.calls); name != "" {
				add(n, name, "calls "+name)
			}
		case *ast.FuncLit:
			return runsDuringInit(n, stack)
		}
		return true
	})
	return out
}

func initCallName(expr ast.Expr, calls map[string]string) string {
	switch fn := ast.Unparen(expr).(type) {
	case *ast.Ident:
		if fn.Obj == nil {
			return calls[fn.Name]
		}
	case *ast.SelectorExpr:
		if pkg, ok := fn.X.(*ast.Ident); ok && pkg.Obj == nil {
			return calls[pkg.Name+"."+fn.Sel.Name]
		}
	}
	return ""
}

// A literal's body runs during init when the literal itself is called
// synchronously or deferred. Callbacks and goroutine bodies have other lifetimes.
func runsDuringInit(lit *ast.FuncLit, stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		switch parent := stack[i].(type) {
		case *ast.ParenExpr:
			continue
		case *ast.CallExpr:
			if ast.Unparen(parent.Fun) != lit {
				return false
			}
			if i > 0 {
				_, async := stack[i-1].(*ast.GoStmt)
				return !async
			}
			return true
		default:
			return false
		}
	}
	return false
}
