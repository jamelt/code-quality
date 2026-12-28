package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"

	"codequality/config"
	"codequality/java"
	"codequality/model"
	"codequality/ratchet"
	"codequality/report"
	"codequality/rust"
	"codequality/score"
	"codequality/shell"
)

const checkHelp = `Runs every checker that applies to the repository, one report each:
go when it has Go files, bash when it has shell scripts, python when a
python.projects entry has a pyproject.toml (the root by default), java and rust
when they have source files, web when the settings list frontend.projects, i18n when
they name i18n.catalog.

The last line sums them up: CODEQUALITY FAIL names the checkers that
failed, ERROR the ones that could not run; otherwise PASS (with --base or
--baseline) or REPORT. It ends with revision=<commit of this binary>.`

// checker is one subcommand that check may run.
type checker struct {
	name    string
	applies func(cfg *config.Config, root string) (bool, error)
	run     func(f flags, out io.Writer) (bool, error)
}

var checkers = []checker{
	{"go", hasGoFiles, run},
	{"bash", hasScripts, runShell},
	{"python", hasPythonProject, runPython},
	{"java", hasJavaFiles, runJava},
	{"rust", hasRustFiles, runRust},
	{"web", func(cfg *config.Config, _ string) (bool, error) { return len(cfg.Frontend.Projects) > 0, nil }, runWeb},
	{"i18n", func(cfg *config.Config, _ string) (bool, error) { return cfg.I18N.Catalog != "", nil }, runI18N},
}

func newCheckCommand(f *flags, out io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check [flags]",
		Short: "Run every checker that applies to the repository",
		Long:  checkHelp,
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			failed, err := runCheck(*f, out)
			if err == nil && failed {
				return errFailed
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&f.deadcode, "deadcode", false, "also find dead code (Go: type-checks the modules; web: knip; slower)")
	return cmd
}

// checkRun collects the outcome of each checker that ran.
type checkRun struct {
	ran, failed, errs []string
}

// runCheck runs the checkers that apply and says whether any failed.
func runCheck(f flags, out io.Writer) (bool, error) {
	inv, err := setup(f)
	if err != nil {
		return false, err
	}
	f.root = inv.root
	var cr checkRun
	var results []*model.Result
	f.collect = func(res *model.Result) { results = append(results, res) }
	for _, c := range checkers {
		ok, err := c.applies(inv.cfg, inv.root)
		if err != nil {
			return false, errors.Wrapf(err, "check: %s", c.name)
		}
		if ok {
			cr.one(c, f, out)
		}
	}
	if err := inv.writeCombined(results); err != nil {
		return false, err
	}
	return cr.verdict(f, out)
}

// writeCombined writes --json, --md and --write-baseline once, from every
// checker's results merged; each checker writing them in turn left only the
// last one's findings in the files.
func (inv *invocation) writeCombined(results []*model.Result) error {
	if inv.f.jsonOut == "" && inv.f.mdOut == "" && inv.f.writeBaseline == "" {
		return nil
	}
	res := mergeResults(inv.root, inv.cfg.Score.Grades, results)
	if err := writeFile(inv.f.jsonOut, func(w io.Writer) error { return report.JSON(w, res) }); err != nil {
		return err
	}
	view := report.NewView(res, inv.cfg.Report.Top)
	if err := writeFile(inv.f.mdOut, func(w io.Writer) error { return report.Markdown(w, view) }); err != nil {
		return err
	}
	if inv.f.writeBaseline != "" {
		return ratchet.Write(inv.f.writeBaseline, res.Findings)
	}
	return nil
}

// mergeResults is one result holding every checker's: findings, new
// findings, rules, notes and package scores together, counts and debt summed.
func mergeResults(root string, grades []float64, results []*model.Result) *model.Result {
	out := &model.Result{Root: root, ReportOnly: map[string]bool{}, PackageScores: map[string]model.Score{}}
	scores := make([]model.Score, 0, len(results))
	for _, r := range results {
		out.Files += r.Files
		out.Lines += r.Lines
		out.Findings = append(out.Findings, r.Findings...)
		out.New = append(out.New, r.New...)
		out.Rules = append(out.Rules, r.Rules...)
		out.Notes = append(out.Notes, r.Notes...)
		out.Elapsed += r.Elapsed
		out.NewDebt += r.NewDebt
		if out.Ratchet == "" {
			out.Ratchet = r.Ratchet
		}
		for k, v := range r.ReportOnly {
			out.ReportOnly[k] = out.ReportOnly[k] || v
		}
		for k, v := range r.PackageScores {
			out.PackageScores[k] = v
		}
		scores = append(scores, r.Score)
	}
	out.Score = score.Total(grades, scores...)
	return out
}

// one runs a checker under its own heading; its verdict line stays in the
// output, and an error becomes that checker's ERROR line.
func (cr *checkRun) one(c checker, f flags, out io.Writer) {
	fmt.Fprintf(out, "== code-quality %s\n", c.name)
	sub := f
	sub.paths = nil
	failed, err := c.run(sub, out)
	cr.ran = append(cr.ran, c.name)
	switch {
	case err != nil:
		printError(out, err)
		cr.errs = append(cr.errs, c.name)
	case failed:
		cr.failed = append(cr.failed, c.name)
	}
	fmt.Fprintln(out)
}

func (cr *checkRun) verdict(f flags, out io.Writer) (bool, error) {
	if len(cr.errs) > 0 {
		return false, errors.Errorf("check: %s could not run (see above)", strings.Join(cr.errs, ", "))
	}
	if len(cr.failed) > 0 {
		line := fmt.Sprintf("CODEQUALITY FAIL check: %s failed (of %s)", strings.Join(cr.failed, ", "), strings.Join(cr.ran, ", "))
		_, err := fmt.Fprintln(out, stamped(line))
		return true, err
	}
	what := "nothing to check (no Go files, shell scripts, Python project, Java or Rust files, frontend.projects or i18n.catalog)"
	if len(cr.ran) > 0 {
		what = strings.Join(cr.ran, ", ")
	}
	word := "REPORT"
	if f.diff != "" || f.baseline != "" {
		word = "PASS"
	}
	_, err := fmt.Fprintln(out, stamped("CODEQUALITY "+word+" check: "+what))
	return false, err
}

// hasGoFiles reports whether the repository has a Go file outside the
// excluded paths and hidden directories.
func hasGoFiles(cfg *config.Config, root string) (bool, error) {
	found := false
	err := filepath.WalkDir(root, func(abs string, d fs.DirEntry, err error) error {
		if err != nil || found {
			return err
		}
		rel, _ := filepath.Rel(root, abs)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && (strings.HasPrefix(d.Name(), ".") || cfg.Excluded(rel+"/")) {
				return filepath.SkipDir
			}
			return nil
		}
		found = strings.HasSuffix(rel, ".go") && !cfg.Excluded(rel)
		return nil
	})
	return found, err
}

// hasPythonProject reports whether a python.projects entry is a Python
// project (has a pyproject.toml).
func hasPythonProject(cfg *config.Config, root string) (bool, error) {
	for _, p := range cfg.Python.Projects {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p), "pyproject.toml")); err == nil {
			return true, nil
		}
	}
	return false, nil
}

func hasJavaFiles(cfg *config.Config, root string) (bool, error) {
	files, err := java.Find(cfg, root)
	return len(files) > 0, err
}

func hasRustFiles(cfg *config.Config, root string) (bool, error) {
	files, err := rust.Find(cfg, root)
	return len(files) > 0, err
}

func hasScripts(cfg *config.Config, root string) (bool, error) {
	rels, err := shell.Find(root, []string{root}, cfg.Excluded)
	return len(rels) > 0, err
}
