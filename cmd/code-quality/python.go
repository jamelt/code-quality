package main

import (
	"context"
	"io"

	"github.com/spf13/cobra"

	"codequality/python"
)

const pythonHelp = `Checks Python: cognitive and cyclomatic complexity, function length,
nested ifs, duplication, signatures, bool flag parameters, else after
return, commented-out code, unittest-style assertions, class cohesion,
pass-through classes, setter injection, docstrings, import rules and,
with --deadcode, unused code.

Each project in python.projects (default: the repository root) must be a
uv project: pyproject.toml with project.requires-python, and a synced
.venv (or $UV_PROJECT_ENVIRONMENT). The tools come from that environment,
at the versions uv.lock pins: ruff, complexipy and jscpd, plus vulture for
--deadcode (uv add --dev ruff complexipy jscpd vulture). A missing tool is
an error, never a silent skip.

PATH is a directory or file inside a project; the default is every file
in the projects.`

func newPythonCommand(f *flags, out io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "python [flags] [PATH ...]",
		Aliases: []string{"py"},
		Short:   "Check Python code (uv projects)",
		Long:    pythonHelp,
	}
	cmd.Flags().BoolVar(&f.deadcode, "deadcode", false, "also find unused functions, classes and unreachable code (vulture)")
	return checkerCommand(cmd, f, func(f flags) (bool, error) { return runPython(f, out) })
}

// runPython checks Python code, writes the reports and says whether the run
// failed.
func runPython(f flags, out io.Writer) (bool, error) {
	inv, err := setup(f)
	if err != nil {
		return false, err
	}
	if f.deadcode {
		inv.cfg.Python.Rules.Deadcode.Enabled = true
	}
	sp, err := newSlowPath(f, inv.cfg, inv.root)
	if err != nil {
		return false, err
	}
	paths := inRepo(f, inv.root, f.paths)
	opts := python.Options{Root: inv.root, Paths: paths, DiffRef: f.diff, Baseline: f.baseline, LLM: sp.runner, Notes: sp.notes}
	res, err := python.Run(context.Background(), inv.cfg, opts)
	if err != nil {
		return false, err
	}
	return inv.finish(res, out)
}
