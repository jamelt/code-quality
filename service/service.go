// Package service runs a whole check: find and parse the files, apply the
// rules, and, in ratchet mode, keep only what is new or worse.
package service

import (
	"context"
	"go/ast"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"codequality/base"

	"codequality/config"
	"codequality/gitdiff"
	"codequality/llm"
	"codequality/model"
	"codequality/ratchet"
	"codequality/rules"
	"codequality/score"
	"codequality/source"
)

// Options says what to check and against what.
type Options struct {
	Root     string   // findings are relative to this directory
	Paths    []string // files or directories in scope
	DiffRef  string   // ratchet against the merge base of this git ref
	Baseline string   // ratchet against this baseline file
	// LLM, when set, runs the slow path: advice from a language model.
	LLM *llm.Runner
	// Notes start the result's notes, such as why the slow path was skipped.
	Notes []string
}

// Run checks the paths with cfg.
func Run(ctx context.Context, cfg *config.Config, opts Options) (*model.Result, error) {
	start := time.Now()
	files, err := load(cfg, opts)
	if err != nil {
		return nil, err
	}
	findings, err := check(cfg, files)
	if err != nil {
		return nil, err
	}
	lines := linesByPackage(files)
	res := &model.Result{
		Root: opts.Root, Files: len(files), Findings: findings,
		Rules: model.GoRules, ReportOnly: reportOnly(cfg, model.GoRules), Notes: opts.Notes,
	}
	run := checkRun{cfg: cfg, opts: opts, files: files, res: res}
	diff, err := run.applyRatchet()
	if err != nil {
		return nil, err
	}
	if err := run.slowPath(ctx, diff); err != nil {
		return nil, err
	}
	for _, n := range lines {
		res.Lines += n
	}
	grades := cfg.Score.Grades
	score.Scale{Rules: &cfg.Rules, Grades: grades}.Fill(res, lines)
	res.Elapsed = time.Since(start)
	return res, nil
}

func load(cfg *config.Config, opts Options) ([]*source.File, error) {
	paths, err := source.Find(opts.Root, opts.Paths, cfg.Excluded)
	if err != nil {
		return nil, err
	}
	files, err := source.Parse(opts.Root, paths)
	if err != nil || !cfg.SkipGenerated {
		return files, err
	}
	return source.WithoutGenerated(files), nil
}

func check(cfg *config.Config, files []*source.File) ([]model.Finding, error) {
	findings := rules.New(cfg).Files(files)
	dupl, err := rules.Duplicates(files, &cfg.Rules.Dupl)
	if err != nil {
		return nil, err
	}
	dead, err := rules.Deadcode(files, &cfg.Rules.Deadcode)
	if err != nil {
		return nil, err
	}
	all := append(append(findings, dupl...), dead...)
	all = append(all, rules.Cohesion(files, &cfg.Rules.Cohesion)...)
	all = append(all, rules.Passthrough(files, &cfg.Rules.Passthrough)...)
	all = append(all, rules.TypeSize(files, &cfg.Rules.TypeSize)...)
	model.MarkReportOnly(all, func(f model.Finding) bool {
		r := cfg.Rules.Get(f.Rule)
		return r != nil && r.ReportOnlyTests && strings.HasSuffix(f.File, "_test.go")
	})
	base.Sort(all)
	return all, nil
}

// checkRun is one run's configuration, options, parsed files and the
// result being filled.
type checkRun struct {
	cfg   *config.Config
	opts  Options
	files []*source.File
	res   *model.Result
}

// applyRatchet fills res.New; it returns the diff in --diff mode.
func (r checkRun) applyRatchet() (*gitdiff.Diff, error) {
	opts, res := r.opts, r.res
	switch {
	case opts.DiffRef != "":
		d, err := gitdiff.Open(opts.Root, opts.DiffRef, "*.go")
		if err != nil {
			return nil, err
		}
		res.New, err = r.againstDiff(d)
		res.Ratchet = "changes since " + opts.DiffRef + " (merge base " + d.Base[:min(10, len(d.Base))] + ")"
		return d, err
	case opts.Baseline != "":
		base, err := ratchet.Load(opts.Baseline)
		if err != nil {
			return nil, err
		}
		res.New = ratchet.Worse(res.Findings, base, nil)
		res.Ratchet = "baseline " + opts.Baseline
	}
	return nil, nil
}

// againstDiff keeps findings on added lines whose group is new or worse than
// in the same file at the merge base.
func (r checkRun) againstDiff(d *gitdiff.Diff) ([]model.Finding, error) {
	head := r.res.Findings
	base, err := baseFindings(r.cfg, d, r.files)
	if err != nil {
		return nil, err
	}
	r.res.Notes = append(r.res.Notes, base.notes...)
	touched := func(f model.Finding) bool {
		from, to := f.Span()
		return d.Touches(f.File, from, to)
	}
	return ratchet.Worse(head, ratchet.Groups(base.findings), touched), nil
}

// baseRun applies the per-file rules to the base version of the changed
// files.
type baseRun struct {
	cfg      *config.Config
	d        *gitdiff.Diff
	fset     *token.FileSet
	checker  *rules.Checker
	heads    map[string]*source.File
	pkgTypes map[string]map[string]bool
	notes    []string // base versions that no longer parse
}

// baseSet is what the base versions of the changed files give: their
// findings, and notes on the ones that could not be compared.
type baseSet struct {
	findings []model.Finding
	notes    []string
}

// baseFindings runs the per-file rules on the base version of each changed
// file in scope, a file git renamed or copied at its old name, and reports
// the findings under the working-tree name, a method's receiver type renamed
// with the method included. Duplication and dead code have no base, so any
// of their findings on added lines count as new.
func baseFindings(cfg *config.Config, d *gitdiff.Diff, files []*source.File) (baseSet, error) {
	run := newBaseRun(cfg, d, files)
	var out []model.Finding
	for _, rel := range append(d.Files(), d.Moved()...) {
		findings, err := run.findingsFor(rel)
		if err != nil {
			return baseSet{}, err
		}
		out = append(out, findings...)
	}
	return baseSet{findings: out, notes: run.notes}, nil
}

func newBaseRun(cfg *config.Config, d *gitdiff.Diff, files []*source.File) *baseRun {
	heads, pkgTypes := indexHeads(files)
	return &baseRun{cfg: cfg, d: d, fset: token.NewFileSet(), checker: rules.New(cfg), heads: heads, pkgTypes: pkgTypes}
}

// findingsFor runs the per-file rules on the base version of the file now
// at rel and reports each finding under the working-tree name, a method
// remapped to its working-tree receiver type.
func (r *baseRun) findingsFor(rel string) ([]model.Finding, error) {
	head := r.heads[rel]
	if head == nil {
		return nil, nil
	}
	f, err := r.parseBase(rel)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, nil
	}
	remap := remapKey(f.Methods(), head.Methods(), r.pkgTypes[head.Dir])
	var out []model.Finding
	for _, finding := range r.checker.File(f) {
		finding.File = rel
		finding.Package = head.Dir
		finding.Func = remap(finding.Func)
		out = append(out, finding)
	}
	return out, nil
}

// parseBase parses the base version of the file now at rel.
func (r *baseRun) parseBase(rel string) (*source.File, error) {
	baseRel := r.d.BaseRel(rel)
	data, err := r.d.BaseContent(baseRel)
	if err != nil {
		return nil, err
	}
	f, err := source.ParseBytes(r.fset, source.Content{Abs: filepath.Join(r.d.Root, baseRel), Rel: baseRel, Data: data})
	if err != nil {
		r.notes = append(r.notes, model.UnparsedBaseNote(baseRel, err))
		return nil, nil
	}
	if r.cfg.SkipGenerated && ast.IsGenerated(f.AST) {
		return nil, nil
	}
	return f, nil
}

// indexHeads maps each working-tree file by relative path and each
// directory to the type names declared in it.
func indexHeads(files []*source.File) (map[string]*source.File, map[string]map[string]bool) {
	heads := map[string]*source.File{}
	pkgTypes := map[string]map[string]bool{}
	for _, f := range files {
		heads[f.Rel] = f
		if pkgTypes[f.Dir] == nil {
			pkgTypes[f.Dir] = map[string]bool{}
		}
		for name := range f.Types() {
			pkgTypes[f.Dir][name] = true
		}
	}
	return heads, pkgTypes
}

// methodSet is a file's methods indexed by receiver type.
type methodSet struct {
	methods []source.Method
	byRecv  map[string][]string
}

// remapKey maps a base method's key onto the working tree, where its
// receiver type may be renamed: the method name is the same and either the
// receiver types match ignoring case or the base type is gone from the
// package while the head type has every method name the base type had.
func remapKey(base, head []source.Method, pkgTypes map[string]bool) func(key string) string {
	baseSet, headSet := newMethodSet(base), newMethodSet(head)
	return func(key string) string {
		recv, name := splitKey(key)
		if recv == "" {
			return key
		}
		if form := headSet.matchFold(recv, name); form != "" {
			return form
		}
		if pkgTypes[recv] {
			return key
		}
		if form := headSet.matchCovered(baseSet, recv, name); form != "" {
			return form
		}
		return key
	}
}

func newMethodSet(methods []source.Method) methodSet {
	return methodSet{methods: methods, byRecv: methodNames(methods)}
}

// matchFold returns the form of a method in h with the given name and a
// receiver type that matches ignoring case.
func (h methodSet) matchFold(recv, name string) string {
	for _, m := range h.methods {
		if r, n := splitKey(m.Form); n == name && strings.EqualFold(r, recv) {
			return m.Form
		}
	}
	return ""
}

// matchCovered returns the form of a method in h on a receiver type whose
// method names cover every name the base type declared; the types are tried
// in sorted order so the match is deterministic.
func (h methodSet) matchCovered(base methodSet, recv, name string) string {
	for _, recvType := range h.recvTypes() {
		if !covers(h.byRecv[recvType], base.byRecv[recv]) {
			continue
		}
		if form := h.find(recvType, name); form != "" {
			return form
		}
	}
	return ""
}

// recvTypes returns the receiver types in h in sorted order.
func (h methodSet) recvTypes() []string {
	out := make([]string, 0, len(h.byRecv))
	for recvType := range h.byRecv {
		out = append(out, recvType)
	}
	slices.Sort(out)
	return out
}

// find returns the form of the method in h on receiver type recv with the
// given name.
func (h methodSet) find(recv, name string) string {
	for _, m := range h.methods {
		if r, n := splitKey(m.Form); r == recv && n == name {
			return m.Form
		}
	}
	return ""
}

// methodNames maps each receiver type to the method names a file declares on
// it.
func methodNames(ms []source.Method) map[string][]string {
	out := map[string][]string{}
	for _, m := range ms {
		_, name := splitKey(m.Form)
		out[m.Recv] = append(out[m.Recv], name)
	}
	return out
}

// covers reports whether have names every method of want.
func covers(have, want []string) bool {
	names := map[string]bool{}
	for _, n := range have {
		names[n] = true
	}
	for _, n := range want {
		if !names[n] {
			return false
		}
	}
	return true
}

// splitKey splits a method key "(*T).name" into receiver type "T" and name
// "name"; a plain function name has no receiver.
func splitKey(key string) (recv, name string) {
	if !strings.HasPrefix(key, "(") {
		return "", key
	}
	i := strings.Index(key, ").")
	if i < 0 {
		return "", key
	}
	return strings.TrimPrefix(key[1:i], "*"), key[i+2:]
}

func reportOnly(cfg *config.Config, rules []model.RuleInfo) map[string]bool {
	out := map[string]bool{}
	for _, r := range rules {
		if !cfg.Rules.Gates(r.Name) {
			out[r.Name] = true
		}
	}
	return out
}

func linesByPackage(files []*source.File) map[string]int {
	out := map[string]int{}
	for _, f := range files {
		out[f.Dir] += f.Fset.File(f.AST.Pos()).LineCount()
	}
	return out
}
