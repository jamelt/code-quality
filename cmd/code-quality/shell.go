package main

import (
	"context"
	"io"

	"github.com/spf13/cobra"

	"codequality/shell"
)

const shellHelp = `Checks bash and sh scripts: complexity, function length, nesting,
logic outside functions, duplication, commented-out code, ShellCheck and
shfmt formatting.

PATH is a directory (searched recursively) or a file; the default is ".".
Scripts are files ending in .sh, .bash or .bats, or with a bash or sh
shebang. Needs shellcheck on PATH, and jscpd from a frontend project's
node_modules, code-quality's own (make tools) or PATH; a missing tool is an
error unless its rule is disabled in the shell block of the config.

--llm adds report-only advice on naming, comments and how to split long
functions (see the llm settings).`

func newShellCommand(f *flags, out io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:     "bash [flags] [PATH ...]",
		Aliases: []string{"sh", "shell"},
		Short:   "Check shell scripts (bash, sh)",
		Long:    shellHelp,
		RunE: func(_ *cobra.Command, args []string) error {
			f.paths = args
			failed, err := runShell(*f, out)
			if err == nil && failed {
				return errFailed
			}
			return err
		},
	}
}

// runShell checks shell scripts, writes the reports and says whether the
// run failed.
func runShell(f flags, out io.Writer) (bool, error) {
	inv, err := setup(f)
	if err != nil {
		return false, err
	}
	sp, err := newSlowPath(f, inv.cfg, inv.root)
	if err != nil {
		return false, err
	}
	opts := shell.Options{Root: inv.root, Paths: inRepo(f, inv.root, trimPatterns(f.paths)), DiffRef: f.diff, Baseline: f.baseline, LLM: sp.runner, Notes: sp.notes}
	res, err := shell.Run(context.Background(), inv.cfg, opts)
	if err != nil {
		return false, err
	}
	return inv.finish(res, out)
}
