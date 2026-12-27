package shell

import (
	"os/exec"
	"path"

	"github.com/pkg/errors"
	"mvdan.cc/sh/v3/syntax"

	"codequality/base"
	"codequality/config"
	"codequality/model"
)

// scan is what one pass over a set of scripts found.
type scan struct {
	findings []model.Finding
	parsed   []*Script
	scripts  int
	lines    int            // non-blank lines in all scripts
	dirLines map[string]int // non-blank lines per directory, for scores
}

// check runs every rule on the scripts at rels under root: the per-script
// rules, then ShellCheck and jscpd (found at jscpd) over all of them.
func (c *Checker) check(root, jscpd string, rels []string) (*scan, error) {
	res := &scan{dirLines: map[string]int{}}
	var scripts []*Script
	for _, rel := range rels {
		s, err := Parse(root, rel)
		if err != nil {
			fd, err := unreadable(root, rel, err)
			if err != nil {
				return nil, err
			}
			if c.cfg.Rules.Get(fd.Rule).Applies(rel) {
				res.findings = append(res.findings, fd)
			}
			continue
		}
		scripts = append(scripts, s)
		res.lines += s.Lines
		res.dirLines[s.Dir] += s.Lines
		res.findings = append(res.findings, c.Script(s)...)
	}
	res.parsed, res.scripts = scripts, len(scripts)
	tools, err := c.tools(root, jscpd, scripts)
	if err != nil {
		return nil, err
	}
	res.findings = append(res.findings, tools...)
	base.Sort(res.findings)
	return res, nil
}

// tools runs the external checkers, each on the scripts its rule covers.
func (c *Checker) tools(root, jscpd string, scripts []*Script) ([]model.Finding, error) {
	rs := &c.cfg.Rules
	var out []model.Finding
	if sc := covered(&rs.ShellCheck, scripts); len(sc) > 0 {
		fs, err := shellcheck(root, c.cfg.ShellCheck, sc)
		if err != nil {
			return nil, err
		}
		out = append(out, fs...)
	}
	if dup := covered(&rs.Dupl, scripts); len(dup) > 0 {
		fs, err := c.duplicates(jscpd, dup)
		if err != nil {
			return nil, err
		}
		out = append(out, fs...)
	}
	return out, nil
}

func covered(r *config.Rule, scripts []*Script) []*Script {
	var out []*Script
	for _, s := range scripts {
		if r.Applies(s.Rel) {
			out = append(out, s)
		}
	}
	return out
}

// unreadable turns a script the parser rejects into a finding at the line
// it names, so one odd file never stops the run. bash itself decides which
// rule: a script bash rejects is broken (parse); one bash accepts uses
// syntax the parser does not know, such as a zsh fallback in an expansion
// bash never evaluates, so it is only reported as not analyzed.
func unreadable(root, rel string, perr error) (model.Finding, error) {
	fd := model.Finding{Rule: model.RuleParse, File: rel, Package: path.Dir(rel), Value: 1, Message: perr.Error()}
	fd.Line = errorLine(perr)
	ok, err := bashAccepts(absPath(root, rel))
	if err != nil {
		return fd, err
	}
	if ok {
		fd.Rule = model.RuleUnanalyzed
		fd.Message = "not analyzed: bash accepts it, but " + fd.Message
	}
	return fd, nil
}

// errorLine is the line a parse error names, or 1 when it names none.
func errorLine(err error) int {
	var pe syntax.ParseError
	if errors.As(err, &pe) {
		return int(pe.Pos.Line())
	}
	var le syntax.LangError
	if errors.As(err, &le) {
		return int(le.Pos.Line())
	}
	return 1
}

// bashAccepts reports whether bash -n reads the script without a syntax error.
func bashAccepts(file string) (bool, error) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		return false, errors.Wrap(err, "bash is needed to check scripts the parser rejects")
	}
	err = exec.Command(bash, "-n", file).Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return false, nil
	}
	if err != nil {
		return false, errors.Wrap(err, "bash -n")
	}
	return true, nil
}
