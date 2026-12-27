// Package rust measures source-level Rust quality without loading or building
// the checked project.
package rust

import (
	"context"
	"errors"
	"path"
	"time"

	"codequality/base"
	"codequality/config"
	"codequality/measured"
	"codequality/model"
	"codequality/score"
)

// Options selects the source scope and the comparison for a run.
type Options struct {
	Root, DiffRef, Baseline string
	Paths                   []string
}

type checker struct {
	cfg      *config.Config
	bin      string
	files    []measured.Source
	editions map[string]int
}

// Run checks the selected Rust sources and returns a scored report.
func Run(ctx context.Context, cfg *config.Config, opts Options) (*model.Result, error) {
	start := time.Now()
	all, err := Find(cfg, opts.Root)
	if err != nil {
		return nil, err
	}
	var files []measured.Source
	for _, file := range all {
		if measured.UnderAny(opts.Root, opts.Paths, file.Rel) {
			files = append(files, file)
		}
	}
	c := checker{cfg: cfg, files: files}
	if err := c.prepare(opts.Root); err != nil {
		return nil, err
	}
	res, dirLines, err := c.head(ctx, opts.Root)
	if err != nil {
		return nil, err
	}
	if err := c.ratchet(ctx, opts, res); err != nil {
		return nil, err
	}
	base.Sort(res.New)
	score.Scale{Rules: &cfg.Rust.Rules, Grades: cfg.Score.Grades}.Fill(res, dirLines)
	res.Elapsed = time.Since(start)
	return res, nil
}

func (c *checker) prepare(root string) error {
	if len(c.files) == 0 {
		return nil
	}
	var err error
	c.editions, err = editions(root, c.files, c.cfg.Rust.Edition)
	if err != nil {
		return err
	}
	c.bin, err = FindHelper(root)
	return err
}

func (c *checker) read(ctx context.Context, root string, files []measured.Source) ([]input, error) {
	inputs, err := loadInputs(root, files)
	if err != nil {
		return nil, err
	}
	return inputs, c.measure(ctx, inputs)
}

func (c *checker) head(ctx context.Context, root string) (*model.Result, map[string]int, error) {
	inputs, err := c.read(ctx, root, c.files)
	if err != nil {
		return nil, nil, err
	}
	res := &model.Result{Root: root, Rules: model.RustRules, ReportOnly: map[string]bool{}}
	for _, rule := range model.RustRules {
		res.ReportOnly[rule.Name] = !c.cfg.Rust.Rules.Gates(rule.Name)
	}
	dirLines := map[string]int{}
	for i := range inputs {
		file := &inputs[i]
		if c.skip(file) {
			continue
		}
		res.Files++
		res.Lines += file.facts.Lines
		dirLines[path.Dir(file.Rel)] += file.facts.Lines
		res.Findings = append(res.Findings, c.findings(file)...)
	}
	clones, err := c.duplicates(ctx, root, inputs)
	if err != nil {
		return nil, nil, err
	}
	res.Findings = append(res.Findings, clones...)
	base.Sort(res.Findings)
	return res, dirLines, nil
}

func (c *checker) skip(file *input) bool { return c.cfg.SkipGenerated && file.facts.Generated }

func (c *checker) ratchet(ctx context.Context, opts Options, res *model.Result) error {
	r := measured.Ratchet{Root: opts.Root, DiffRef: opts.DiffRef, Baseline: opts.Baseline,
		Pathspec: "*.rs", TmpPrefix: "codequality-rustbase-"}
	return r.Apply(res, func(tree measured.BaseTree) ([]model.Finding, error) {
		changed := append(tree.Diff.Files(), tree.Diff.Moved()...)
		baseFiles, err := tree.Write(c.files, changed)
		if err != nil {
			return nil, err
		}
		inputs, err := c.read(ctx, tree.Dir, baseFiles)
		if err != nil {
			return nil, err
		}
		return c.baseFindings(tree, res, inputs), nil
	})
}

func (c *checker) baseFindings(tree measured.BaseTree, res *model.Result, inputs []input) []model.Finding {
	var findings []model.Finding
	for i := range inputs {
		file := &inputs[i]
		if c.skip(file) {
			continue
		}
		if err := file.facts.Error; err != nil {
			res.Notes = append(res.Notes, model.UnparsedBaseNote(tree.Diff.BaseRel(file.Rel), errors.New(err.Msg)))
		}
		findings = append(findings, c.findings(file)...)
	}
	return findings
}
