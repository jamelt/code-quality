package rules

import (
	"fmt"
	"go/ast"
	"sort"
	"strings"

	"codequality/base"
	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// typeInfo is what the cohesion rule learns about one struct type in a
// package: where it is declared and what each method touches.
type typeInfo struct {
	file    *source.File
	line    int
	methods map[string]*methodUse
}

// methodUse is the receiver fields a method reads or writes and the
// receiver methods it calls (names, resolved once all methods are known).
type methodUse struct {
	selected map[string]bool
}

// Cohesion reports struct types whose methods fall into unrelated groups
// (LCOM4 above 1): two methods are related when they share a field or one
// calls the other. Methods that touch no state, and one-statement methods
// such as getters, are left out: a type with Name() and Size() is not doing
// two jobs. Only methods in the type's own
// package count, and embedded fields count as fields.
func Cohesion(files []*source.File, r *config.Rule) []model.Finding {
	if !r.Enabled {
		return nil
	}
	var out []model.Finding
	for _, pkg := range byPackage(files, r) {
		out = append(out, packageCohesion(pkg, r.MinMethods)...)
	}
	base.Sort(out)
	return out
}

func byPackage(files []*source.File, r *config.Rule) [][]*source.File {
	dirs := map[string][]*source.File{}
	for _, f := range files {
		if r.Applies(f.Rel) {
			dirs[f.Dir] = append(dirs[f.Dir], f)
		}
	}
	out := make([][]*source.File, 0, len(dirs))
	for _, fs := range dirs {
		out = append(out, fs)
	}
	return out
}

func packageCohesion(files []*source.File, minMethods int) []model.Finding {
	types := structTypes(files)
	for _, f := range files {
		collectMethods(f, types)
	}
	var out []model.Finding
	for name, t := range types {
		groups := methodGroups(t)
		if stateful(t) >= minMethods && len(groups) > 1 {
			out = append(out, cohesionFinding(name, t, groups))
		}
	}
	return out
}

func structTypes(files []*source.File) map[string]*typeInfo {
	types := map[string]*typeInfo{}
	for _, f := range files {
		ast.Inspect(f.AST, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			if _, isStruct := ts.Type.(*ast.StructType); isStruct {
				types[ts.Name.Name] = &typeInfo{file: f, line: f.Line(ts.Pos()), methods: map[string]*methodUse{}}
			}
			return false
		})
	}
	return types
}

func collectMethods(f *source.File, types map[string]*typeInfo) {
	for _, d := range f.AST.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || fn.Body == nil || len(fn.Recv.List[0].Names) == 0 {
			continue
		}
		if len(fn.Body.List) < 2 {
			continue // accessors and one-line wrappers would split any type
		}
		t := types[baseType(fn.Recv.List[0].Type)]
		if t == nil {
			continue
		}
		t.methods[fn.Name.Name] = &methodUse{selected: receiverSelections(fn.Body, fn.Recv.List[0].Names[0].Name)}
	}
}

// receiverSelections are the names selected on the receiver: recv.x, recv.m().
func receiverSelections(body *ast.BlockStmt, recv string) map[string]bool {
	out := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); ok && x.Name == recv {
			out[sel.Sel.Name] = true
		}
		return true
	})
	return out
}

// baseType strips pointers and type parameters from a receiver type.
func baseType(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return baseType(t.X)
	case *ast.IndexExpr:
		return baseType(t.X)
	case *ast.IndexListExpr:
		return baseType(t.X)
	case *ast.Ident:
		return t.Name
	}
	return ""
}

func stateful(t *typeInfo) int {
	n := 0
	for _, m := range t.methods {
		if len(m.selected) > 0 {
			n++
		}
	}
	return n
}

// methodGroups is the connected components of the method graph, each sorted.
func methodGroups(t *typeInfo) [][]string {
	parent := map[string]string{}
	var find func(string) string
	find = func(x string) string {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	union := func(a, b string) { parent[find(a)] = find(b) }
	fieldOwner := map[string]string{}
	for name, m := range t.methods {
		if len(m.selected) > 0 {
			parent[name] = name
		}
	}
	for name := range parent {
		for sel := range t.methods[name].selected {
			if _, isMethod := parent[sel]; isMethod {
				union(name, sel)
			} else if owner, seen := fieldOwner[sel]; seen {
				union(name, owner)
			} else if _, isMethod := t.methods[sel]; !isMethod {
				fieldOwner[sel] = name
			}
		}
	}
	return components(parent, find)
}

func components(parent map[string]string, find func(string) string) [][]string {
	byRoot := map[string][]string{}
	for name := range parent {
		root := find(name)
		byRoot[root] = append(byRoot[root], name)
	}
	out := make([][]string, 0, len(byRoot))
	for _, g := range byRoot {
		sort.Strings(g)
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

func cohesionFinding(name string, t *typeInfo, groups [][]string) model.Finding {
	parts := make([]string, len(groups))
	for i, g := range groups {
		parts[i] = "{" + strings.Join(g, " ") + "}"
	}
	msg := fmt.Sprintf("%s does %d unrelated jobs: methods %s share no fields or calls; split the type",
		name, len(groups), strings.Join(parts, " "))
	fd := newFinding(t.file, model.Finding{Rule: model.RuleCohesion, Line: t.line,
		Value: len(groups), Limit: 1, Message: msg})
	fd.Func = name
	return fd
}
