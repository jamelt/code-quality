package main

import (
	"context"
	"io"

	"github.com/spf13/cobra"

	"codequality/java"
)

const javaHelp = `Checks Java: cognitive and cyclomatic complexity, method length, nested
ifs, duplication, signatures, boolean flag parameters, else after return,
commented-out code, hand-rolled test assertions, class cohesion,
pass-through classes, setter and field injection, static initialization,
Javadoc, import rules and, with --deadcode, unused private methods.

Every .java file is checked; no build or classpath is needed. Build output
next to a build file (target, build, out) and generated files are left out.
Needs a JDK 17 or newer (JAVA_HOME, else PATH) and PMD 7 (make java-tools,
or pmd on PATH); a missing tool is an error.

PATH is a directory or file; the default is the whole repository.`

func newJavaCommand(f *flags, out io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "java [flags] [PATH ...]",
		Short: "Check Java code",
		Long:  javaHelp,
	}
	cmd.Flags().BoolVar(&f.deadcode, "deadcode", false, "also find unused private methods (PMD)")
	return checkerCommand(cmd, f, func(f flags) (bool, error) { return runJava(f, out) })
}

// runJava checks Java code, writes the reports and says whether the run
// failed.
func runJava(f flags, out io.Writer) (bool, error) {
	inv, err := setup(f)
	if err != nil {
		return false, err
	}
	if f.deadcode {
		inv.cfg.Java.Rules.Deadcode.Enabled = true
	}
	sp, err := newSlowPath(f, inv.cfg, inv.root)
	if err != nil {
		return false, err
	}
	opts := java.Options{Root: inv.root, Paths: inRepo(f, inv.root, f.paths), DiffRef: f.diff, Baseline: f.baseline, LLM: sp.runner, Notes: sp.notes}
	res, err := java.Run(context.Background(), inv.cfg, opts)
	if err != nil {
		return false, err
	}
	return inv.finish(res, out)
}
