package java

import (
	"path"
	"strings"

	"github.com/pkg/errors"

	"codequality/gitdiff"
	"codequality/measured"
	"codequality/model"
)

// applyRatchet fills res.New in --diff or --baseline mode. The base side of
// a diff is checked with head's JDK and PMD, so a tool upgrade cannot make
// untouched code look worse. Duplication and dead code have no base, so
// their findings on added lines count as new.
func (c *checker) applyRatchet(opts Options, files []measured.Source, res *model.Result) error {
	r := measured.Ratchet{Root: opts.Root, DiffRef: opts.DiffRef, Baseline: opts.Baseline,
		Pathspec: "*.java", TmpPrefix: "codequality-javabase-"}
	return r.Apply(res, func(tree measured.BaseTree) ([]model.Finding, error) {
		return c.baseFindings(tree, files, res)
	})
}

// baseFindings checks the merge-base version of each changed, renamed or
// copied file.
func (c *checker) baseFindings(tree measured.BaseTree, files []measured.Source, res *model.Result) ([]model.Finding, error) {
	changed := append(tree.Diff.Files(), tree.Diff.Moved()...)
	written, err := tree.Write(files, changed)
	if err != nil {
		return nil, err
	}
	was := c.withoutWholeTreeRules()
	t, err := was.check(written)
	if err != nil {
		return nil, err
	}
	for _, f := range written {
		if fm := was.byFile[f.Rel]; fm != nil && fm.Error != nil {
			res.Notes = append(res.Notes, unparsed(tree.Diff, fm))
		}
	}
	return renamed(tree.Diff, t.findings), nil
}

// renamed gives a moved class's base findings its new name: a file is named
// after its top-level class, so a rename changes every function's name.
func renamed(d *gitdiff.Diff, findings []model.Finding) []model.Finding {
	for i := range findings {
		f := &findings[i]
		was, is := stem(d.BaseRel(f.File)), stem(f.File)
		if was == is || f.Func == "" {
			continue
		}
		parts := strings.Split(f.Func, ".")
		for j, part := range parts {
			if part == was {
				parts[j] = is
			}
		}
		f.Func = strings.Join(parts, ".")
	}
	return findings
}

// stem is a file's name without its directory and extension.
func stem(rel string) string {
	return strings.TrimSuffix(path.Base(rel), ".java")
}

// withoutWholeTreeRules is a checker for base versions: duplication and dead
// code compare the whole tree, which has no base.
func (c *checker) withoutWholeTreeRules() *checker {
	cfg := *c.cfg
	cfg.Java.Rules.Dupl.Enabled, cfg.Java.Rules.Deadcode.Enabled = false, false
	return &checker{ctx: c.ctx, cfg: &cfg, root: c.root, jdk: c.jdk}
}

func unparsed(d *gitdiff.Diff, fm *FileMeasure) string {
	return model.UnparsedBaseNote(d.BaseRel(fm.File), errors.New(fm.Error.Msg))
}
