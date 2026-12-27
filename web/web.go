// Package web checks front-end code (Vue single-file components and
// TypeScript): ESLint, jscpd and knip from the project's node_modules for
// what needs a JavaScript parser, and Go for file names, component and
// template size, repeated template markup and the view layout. It returns
// the same model.Result as the Go checks, so reports, the ratchet and the
// debt score work unchanged.
package web

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/pkg/errors"

	"codequality/config"
	"codequality/llm"
	"codequality/model"
	"codequality/score"
	"codequality/source"
)

// Options says what to check and against what.
type Options struct {
	Root     string   // findings are relative to this directory
	Paths    []string // files or directories in scope; default: the projects
	DiffRef  string   // ratchet against the merge base of this git ref
	Baseline string   // ratchet against this baseline file
	// LLM, when set, runs the slow path: advice from a language model.
	LLM *llm.Runner
	// Notes start the result's notes, such as why the slow path was skipped.
	Notes []string
}

// checker runs the checks of one run: the methods share its context,
// config and options.
type checker struct {
	ctx  context.Context
	cfg  *config.Config
	opts Options
}

// scope is a set of files and what the runner saw in each.
type scope struct {
	files []*File
	facts map[string]lintFile // by absolute path
}

// checked is what the per-file checks found in a set of files.
type checked struct {
	findings []model.Finding
	facts    map[string]lintFile // by absolute path
	notes    []string
	comps    []component // Pug templates, for the clone search
}

// Run checks the front-end files under opts.Paths with cfg.
func Run(ctx context.Context, cfg *config.Config, opts Options) (*model.Result, error) {
	start := time.Now()
	c := &checker{ctx: ctx, cfg: cfg, opts: opts}
	files, err := c.find(scopePaths(opts, cfg))
	if err == nil {
		err = requireFiles(files)
	}
	if err != nil {
		return nil, err
	}
	head, err := c.checkAll(files)
	if err != nil {
		return nil, err
	}
	byRel := map[string]*File{}
	for _, f := range files {
		byRel[f.Rel] = f
	}
	model.MarkReportOnly(head.findings, func(fd model.Finding) bool {
		r := cfg.Frontend.Rules.Get(fd.Rule)
		return r != nil && r.ReportOnlyTests && byRel[fd.File] != nil && byRel[fd.File].IsTest
	})
	lines := linesByPackage(builtIn(files))
	for _, f := range files {
		if f.IsJSX() && f.checkedBy(&cfg.Frontend.Rules.MagicStrings) {
			lines[f.Dir] += f.LineCount()
		}
	}
	infos := ruleInfos(&cfg.Frontend.Rules)
	notes := append(append(opts.Notes, head.notes...), exemptNotes(head.findings)...)
	res := &model.Result{
		Root: opts.Root, Files: len(files), Findings: head.findings,
		Rules: infos, ReportOnly: reportOnly(&cfg.Frontend.Rules, infos), Notes: notes,
	}
	diff, err := c.applyRatchet(files, res)
	if err != nil {
		return nil, err
	}
	if err := c.slowPath(scope{builtIn(files), head.facts}, res, diff); err != nil {
		return nil, err
	}
	c.finish(res, lines, start)
	return res, nil
}

func scopePaths(opts Options, cfg *config.Config) []string {
	if len(opts.Paths) > 0 {
		return opts.Paths
	}
	out := make([]string, len(cfg.Frontend.Projects))
	for i, p := range cfg.Frontend.Projects {
		out[i] = path.Join(opts.Root, p)
	}
	return out
}

// checkAll runs the per-file checks project by project, then the checks
// that compare files: duplication, repeated template markup, dead code.
func (c *checker) checkAll(files []*File) (checked, error) {
	all := checked{facts: map[string]lintFile{}}
	for _, project := range projects(files) {
		pf := inProject(files, project)
		one, err := c.checkFiles(project, c.opts.Root, pf)
		if err != nil {
			return checked{}, err
		}
		cross, err := c.crossFile(project, builtIn(pf), one.comps)
		if err != nil {
			return checked{}, err
		}
		all.add(one)
		all.findings = append(all.findings, cross...)
	}
	all.notes = append(all.notes, layoutNotes(all.facts)...)
	sortFindings(all.findings)
	return all, nil
}

// checkFiles runs the checks that look at one file at a time; lintDir is
// where the files live (the root, or a temporary tree of base versions).
func (c *checker) checkFiles(project, lintDir string, files []*File) (checked, error) {
	root := c.opts.Root
	projectDir := path.Join(root, project)
	if err := requireNodeModules(projectDir); err != nil {
		return checked{}, err
	}
	rules := &c.cfg.Frontend.Rules
	own, err := projectRules(projectRoot{root, project}, &c.cfg.Frontend)
	if err != nil {
		return checked{}, err
	}
	spec := lintSpec{Project: projectDir, Cwd: lintDir, Files: absPaths(files), Rules: lintRules(rules), ProjectRules: own}
	out, err := runLint(c.ctx, spec)
	if err != nil {
		return checked{}, err
	}
	ch := checked{facts: map[string]lintFile{}, notes: parseNotes(out.Errors, root)}
	for _, lf := range out.Files {
		ch.facts[lf.File] = lf
	}
	byAbs := indexByAbs(files)
	plain := builtIn(files)
	templates, comps := templateFindings(plain, rules)
	ch.comps = comps
	ch.findings = append(lintFindings(out, byAbs, rules), templates...)
	ch.findings = append(ch.findings, sizeFindings(plain, &rules.ComponentSize)...)
	ch.findings = append(ch.findings, nameFindings(plain, ch.facts, &rules.Filename)...)
	ch.findings = append(ch.findings, layoutFindings(scope{plain, ch.facts}, c.cfg.Frontend.Layout, &rules.ViewLayout)...)
	return ch, nil
}

func (c *checker) crossFile(project string, files []*File, comps []component) ([]model.Finding, error) {
	rules := &c.cfg.Frontend.Rules
	dupl, err := c.duplicates(path.Join(c.opts.Root, project), files, &rules.Dupl)
	if err != nil {
		return nil, err
	}
	dead, err := c.deadcode(project)
	if err != nil {
		return nil, err
	}
	return append(append(dupl, dead...), templateClones(comps, &rules.TemplateClones)...), nil
}

func (c *checked) add(o checked) {
	c.findings = append(c.findings, o.findings...)
	c.notes = append(c.notes, o.notes...)
	for k, v := range o.facts {
		c.facts[k] = v
	}
}

func (c *checker) finish(res *model.Result, lines map[string]int, start time.Time) {
	for _, n := range lines {
		res.Lines += n
	}
	rules, grades := &c.cfg.Frontend.Rules, c.cfg.Score.Grades
	score.Scale{Rules: rules, Grades: grades}.Fill(res, lines)
	res.Elapsed = time.Since(start)
}

// parseNotes tells the reader about files the parser could not read; their
// rules did not run.
func parseNotes(errs []lintError, root string) []string {
	if len(errs) == 0 {
		return nil
	}
	e := errs[0]
	return []string{fmt.Sprintf("web: %d files could not be parsed, e.g. %s:%d: %s", len(errs), source.Rel(root, e.File), e.Line, e.Message)}
}

// ruleInfos are the built-in rules, then each project rule and its
// :exempt rule.
func ruleInfos(rules *config.WebRules) []model.RuleInfo {
	names := rules.ProjectNames()
	if len(names) == 0 {
		return model.WebRules
	}
	out := append([]model.RuleInfo{}, model.WebRules...)
	for _, name := range names {
		out = append(out, model.RuleInfo{Name: name, Title: name, Counted: true},
			model.RuleInfo{Name: name + config.ExemptSuffix, Title: name + " exemptions (never fail)", Counted: true})
	}
	return out
}

// exemptNotes count each project rule's exempted findings, so a reader
// sees them even when the tables are cut short.
func exemptNotes(fs []model.Finding) []string {
	count, files := map[string]int{}, map[string]map[string]bool{}
	for _, f := range fs {
		name, ok := strings.CutSuffix(f.Rule, config.ExemptSuffix)
		if !ok {
			continue
		}
		count[name]++
		if files[name] == nil {
			files[name] = map[string]bool{}
		}
		files[name][f.File] = true
	}
	var out []string
	for name, n := range count {
		out = append(out, fmt.Sprintf("web: %s: %d exempt findings in %d files, listed under %s%s",
			name, n, len(files[name]), name, config.ExemptSuffix))
	}
	sort.Strings(out)
	return out
}

func reportOnly(rules *config.WebRules, infos []model.RuleInfo) map[string]bool {
	out := map[string]bool{}
	for _, r := range infos {
		if !rules.Gates(r.Name) {
			out[r.Name] = true
		}
	}
	return out
}

func requireFiles(files []*File) error {
	if len(files) == 0 {
		return errors.New("web: no front-end files in scope; check frontend.projects in the config")
	}
	return nil
}

func sortFindings(fs []model.Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		if fs[i].File != fs[j].File {
			return fs[i].File < fs[j].File
		}
		if fs[i].Line != fs[j].Line {
			return fs[i].Line < fs[j].Line
		}
		return fs[i].Rule < fs[j].Rule
	})
}
