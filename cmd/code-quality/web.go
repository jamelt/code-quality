package main

import (
	"context"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"codequality/web"
)

const webHelp = `Checks Vue single-file components and TypeScript: complexity, length,
nesting, duplication, template size and repeated markup, component rules
(<script setup lang="ts">, template and style languages, scoped styles, no
any, kebab-case files) and naming.

PATH is a directory or file inside one of the config's frontend.projects;
the default is every project. ESLint, jscpd and knip load from the project's
node_modules, so run npm install there first.`

func newWebCommand(f *flags, out io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "web [flags] [PATH ...]",
		Short: "Check front-end code (Vue, TypeScript)",
		Long:  webHelp,
	}
	cmd.Flags().BoolVar(&f.deadcode, "deadcode", false, "also find unused files, exports and dependencies (knip; slower)")
	return checkerCommand(cmd, f, func(f flags) (bool, error) { return runWeb(f, out) })
}

// runWeb checks front-end code, writes the reports and says whether the run
// failed.
func runWeb(f flags, out io.Writer) (bool, error) {
	inv, err := setup(f)
	if err != nil {
		return false, err
	}
	if f.deadcode {
		inv.cfg.Frontend.Rules.Deadcode.Enabled = true
	}
	sp, err := newSlowPath(f, inv.cfg, inv.root)
	if err != nil {
		return false, err
	}
	paths := make([]string, len(f.paths))
	for i, p := range f.paths {
		paths[i] = strings.TrimSuffix(p, "...")
	}
	opts := web.Options{Root: inv.root, Paths: inRepo(f, inv.root, paths), DiffRef: f.diff, Baseline: f.baseline, LLM: sp.runner, Notes: sp.notes}
	res, err := web.Run(context.Background(), inv.cfg, opts)
	if err != nil {
		return false, err
	}
	return inv.finish(res, out)
}
