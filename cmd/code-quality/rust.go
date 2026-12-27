package main

import (
	"context"
	"io"

	"github.com/spf13/cobra"

	"codequality/rust"
)

func newRustCommand(f *flags, out io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rust [flags] [PATH ...]",
		Short: "Check Rust code",
		Long:  "Measure Rust complexity, size, duplication, signatures, early exits and imports.\n\nPATH selects source files or directories. The checker reads Rust source directly.\nInstall the parser with make rust-tools and jscpd for duplication with make tools.",
	}
	return checkerCommand(cmd, f, func(f flags) (bool, error) { return runRust(f, out) })
}

func runRust(f flags, out io.Writer) (bool, error) {
	inv, err := setup(f)
	if err != nil {
		return false, err
	}
	opts := rust.Options{Root: inv.root, Paths: inRepo(f, inv.root, f.paths), DiffRef: f.diff, Baseline: f.baseline}
	res, err := rust.Run(context.Background(), inv.cfg, opts)
	if err != nil {
		return false, err
	}
	return inv.finish(res, out)
}
