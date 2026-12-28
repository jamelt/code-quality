// Command code-quality reports code-quality debt (complexity, length,
// nesting, duplication, cohesion, test-assertion style, wiring and import
// rules, dead code) for a whole codebase or a subtree, one subcommand per
// language, and can ratchet: fail only on findings that are new or worse
// than a git base or a saved baseline.
//
// Usage:
//
//	code-quality check [--repo DIR] [--base REF]
//	code-quality go [flags] [PATH ...]
//	code-quality bash [flags] [PATH ...]
//	code-quality python [flags] [PATH ...]
//	code-quality java [flags] [PATH ...]
//	code-quality rust [flags] [PATH ...]
//	code-quality web [flags] [PATH ...]
//	code-quality i18n [flags]
//
// The last line printed is "CODEQUALITY REPORT ...", "CODEQUALITY PASS ...",
// "CODEQUALITY FAIL ..." or "CODEQUALITY ERROR ...", and ends with
// "revision=<commit of this binary>". Exit status: 0 report or pass, 1 fail,
// 2 error.
package main

import (
	"context"
	"embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"codequality/config"
	"codequality/gitdiff"
	"codequality/llm"
	"codequality/model"
	"codequality/ratchet"
	"codequality/report"
	"codequality/service"
	"codequality/source"
)

const longHelp = `code-quality ranks code-quality debt by package and function (complexity,
length, nesting, duplication, cohesion, signatures, commented-out code, test
style, import and wiring rules) and prices it as a debt score.

With --diff REF or --baseline FILE it ratchets: only findings that are new or
worse fail. The last line is CODEQUALITY REPORT, PASS, FAIL or ERROR, ending in
revision=<commit of this binary>; the exit status is 0, 0, 1 or 2.

Settings come from --config FILE, else --profile NAME (a built-in profile),
else .codequality.yml at the repository root, else the default profile.
--repo and --base are aliases of --root and --diff.`

// repoConfig is the per-repository settings file code-quality looks for.
const repoConfig = ".codequality.yml"

// profiles are the built-in settings; --profile picks one by file name.
//
//go:embed profiles/*.yml
var profiles embed.FS

// errFailed makes the command exit 1 after a report that failed.
var errFailed = errors.New("quality check failed")

type flags struct {
	config, profile, root, diff, baseline, writeBaseline, jsonOut, mdOut string
	llmURL, llmModel, llmProvider, opencodeModel, llmAgent, agentModel   string
	top                                                                  int
	deadcode, failOnAny, llm                                             bool
	paths                                                                []string
	// collect, set by check, takes each checker's result instead of that
	// checker writing --json, --md and --write-baseline itself: check writes
	// them once, from every checker's results together.
	collect func(*model.Result)
}

func main() {
	if err := newCommand(os.Stdout).Execute(); err != nil {
		if errors.Is(err, errFailed) {
			os.Exit(1)
		}
		printError(os.Stdout, err)
		os.Exit(2)
	}
}

// newCommand is the root command: shared report flags, one subcommand per
// language.
func newCommand(out io.Writer) *cobra.Command {
	var f flags
	root := &cobra.Command{
		Use:           "code-quality",
		Short:         "Rank code-quality debt by package and function, or ratchet it",
		Long:          longHelp,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	fl := root.PersistentFlags()
	fl.StringVar(&f.config, "config", "", "YAML settings file (default: the repository's "+repoConfig+", else the default profile)")
	fl.StringVar(&f.profile, "profile", "", "built-in settings to use: "+strings.Join(profileNames(), ", "))
	fl.StringVar(&f.root, "root", "", "repository to check, findings are relative to it (default: the git top level, else the current directory); alias --repo")
	fl.StringVar(&f.diff, "diff", "", "ratchet: report only findings new or worse since the merge base of this git ref; alias --base")
	fl.StringVar(&f.baseline, "baseline", "", "ratchet: report only findings new or worse than this baseline file")
	fl.StringVar(&f.writeBaseline, "write-baseline", "", "save every finding as a baseline file")
	fl.StringVar(&f.jsonOut, "json", "", "also write the full report as JSON to this file")
	fl.StringVar(&f.mdOut, "md", "", "also write the report as Markdown to this file")
	fl.IntVar(&f.top, "top", 0, "rows per ranking table (default from config)")
	fl.BoolVar(&f.failOnAny, "fail", false, "full report: exit 1 when a failing (not report-only) rule has findings")
	fl.BoolVar(&f.llm, "llm", false, "experimental: also ask a language model about reuse, naming, comments and splits (advice only)")
	fl.StringVar(&f.llmProvider, "llm-provider", os.Getenv("CODEQUALITY_LLM_PROVIDER"), "llm provider, overrides llm.provider: auto, opencode, openai, agent or command (env CODEQUALITY_LLM_PROVIDER); alias --llm-backend")
	fl.StringVar(&f.opencodeModel, "opencode-model", os.Getenv("CODEQUALITY_OPENCODE_MODEL"), "provider/model#variant for opencode; overrides llm.opencode-model (env CODEQUALITY_OPENCODE_MODEL)")
	fl.StringVar(&f.llmURL, "llm-url", os.Getenv("CODEQUALITY_LLM_URL"), "OpenAI-compatible base URL; overrides llm.url (env CODEQUALITY_LLM_URL)")
	fl.StringVar(&f.llmModel, "llm-model", os.Getenv("CODEQUALITY_LLM_MODEL"), "endpoint model; overrides llm.model (env CODEQUALITY_LLM_MODEL)")
	fl.StringVar(&f.llmAgent, "llm-agent", os.Getenv("CODEQUALITY_LLM_AGENT"), "agent CLI for --llm-provider agent: "+strings.Join(llm.AgentNames(), ", ")+"; overrides llm.agent (env CODEQUALITY_LLM_AGENT)")
	fl.StringVar(&f.agentModel, "llm-agent-model", os.Getenv("CODEQUALITY_LLM_AGENT_MODEL"), "model the agent CLI uses; overrides llm.agent-model (env CODEQUALITY_LLM_AGENT_MODEL)")
	root.SetGlobalNormalizationFunc(aliasFlags)
	root.AddCommand(newCheckCommand(&f, out), newGoCommand(&f, out), newWebCommand(&f, out),
		newI18NCommand(&f, out), newShellCommand(&f, out), newPythonCommand(&f, out), newJavaCommand(&f, out),
		newRustCommand(&f, out))
	return root
}

// aliasFlags maps the alias flag names onto the flags they stand for.
func aliasFlags(_ *pflag.FlagSet, name string) pflag.NormalizedName {
	switch name {
	case "repo":
		name = "root"
	case "base":
		name = "diff"
	case "llm-backend":
		name = "llm-provider"
	}
	return pflag.NormalizedName(name)
}

func newGoCommand(f *flags, out io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "go [flags] [PATH ...]",
		Short: "Check Go code",
		Long:  `PATH is a directory (checked recursively; "dir/..." works too) or a file; the default is ".".`,
		RunE: func(_ *cobra.Command, args []string) error {
			f.paths = args
			failed, err := run(*f, out)
			if err == nil && failed {
				return errFailed
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&f.deadcode, "deadcode", false, "also find unreachable functions (type-checks the modules; slower)")
	return cmd
}

// checkerCommand makes cmd check its PATH arguments with run.
func checkerCommand(cmd *cobra.Command, f *flags, run func(flags) (bool, error)) *cobra.Command {
	cmd.RunE = func(_ *cobra.Command, args []string) error {
		f.paths = args
		failed, err := run(*f)
		if err == nil && failed {
			return errFailed
		}
		return err
	}
	return cmd
}

// run checks Go code, writes the reports and says whether the run failed.
func run(f flags, out io.Writer) (bool, error) {
	inv, err := setup(f)
	if err != nil {
		return false, err
	}
	if f.deadcode {
		inv.cfg.Rules.Deadcode.Enabled = true
	}
	sp, err := newSlowPath(f, inv.cfg, inv.root)
	if err != nil {
		return false, err
	}
	opts := service.Options{Root: inv.root, Paths: inRepo(f, inv.root, trimPatterns(f.paths)), DiffRef: f.diff, Baseline: f.baseline, LLM: sp.runner, Notes: sp.notes}
	res, err := service.Run(context.Background(), inv.cfg, opts)
	if err != nil {
		return false, err
	}
	return inv.finish(res, out)
}

// invocation is one subcommand's run: its flags, the settings they select
// and the repository root.
type invocation struct {
	f    flags
	cfg  *config.Config
	root string
}

// setup checks the shared flags and loads the config and root.
func setup(f flags) (*invocation, error) {
	if f.diff != "" && f.baseline != "" {
		return nil, errors.New("--diff and --baseline are alternatives; pick one")
	}
	root, err := resolveRoot(f.root)
	if err != nil {
		return nil, err
	}
	cfg, err := loadConfig(f, root)
	if err != nil {
		return nil, err
	}
	if f.top > 0 {
		cfg.Report.Top = f.top
	}
	return &invocation{f: f, cfg: cfg, root: root}, nil
}

// finish writes the reports and says whether the run failed.
func (inv *invocation) finish(res *model.Result, out io.Writer) (bool, error) {
	if err := inv.writeOutputs(res, out); err != nil {
		return false, err
	}
	return failed(inv.f, res), nil
}

// inRepo resolves relative PATH arguments against the repository when it
// was named with --repo/--root, so a run from any directory checks that
// repository; without it they stay relative to the working directory.
func inRepo(f flags, root string, paths []string) []string {
	if f.root == "" {
		return paths
	}
	out := make([]string, len(paths))
	for i, p := range paths {
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		out[i] = p
	}
	return out
}

// trimPatterns accepts Go-style "dir/..." patterns; directories are checked
// recursively anyway.
func trimPatterns(paths []string) []string {
	if len(paths) == 0 {
		return []string{"."}
	}
	out := make([]string, len(paths))
	for i, p := range paths {
		if p = strings.TrimSuffix(strings.TrimSuffix(p, "..."), "/"); p == "" {
			p = "."
		}
		out[i] = p
	}
	return out
}

// loadConfig uses --config, else --profile, else the repository's own
// settings file, else the default profile.
func loadConfig(f flags, root string) (*config.Config, error) {
	if f.config != "" && f.profile != "" {
		return nil, errors.New("--config and --profile are alternatives; pick one")
	}
	if f.config != "" {
		return config.Load(f.config)
	}
	if f.profile != "" {
		return loadProfile(f.profile)
	}
	own := filepath.Join(root, repoConfig)
	if _, err := os.Stat(own); err == nil {
		return config.Load(own)
	}
	return loadProfile("default")
}

func loadProfile(name string) (*config.Config, error) {
	data, err := profiles.ReadFile("profiles/" + name + ".yml")
	if err != nil {
		return nil, errors.Errorf("unknown profile %q: use %s", name, strings.Join(profileNames(), ", "))
	}
	return config.Parse(data, "profile "+name+" (built in)")
}

// profileNames lists the built-in profiles.
func profileNames() []string {
	entries, _ := profiles.ReadDir("profiles")
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), ".yml"))
	}
	return names
}

func resolveRoot(root string) (string, error) {
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", errors.Wrap(err, "working directory")
		}
		root = wd
		if top, err := gitdiff.Toplevel(wd); err == nil {
			root = top
		}
	}
	return source.Resolve(root)
}

func (inv *invocation) writeOutputs(res *model.Result, out io.Writer) error {
	view := report.NewView(res, inv.cfg.Report.Top)
	if err := report.Text(out, view); err != nil {
		return err
	}
	if inv.f.collect != nil {
		inv.f.collect(res)
		_, err := fmt.Fprintln(out, stamped(report.Verdict(res)))
		return err
	}
	if err := writeFile(inv.f.jsonOut, func(w io.Writer) error { return report.JSON(w, res) }); err != nil {
		return err
	}
	if err := writeFile(inv.f.mdOut, func(w io.Writer) error { return report.Markdown(w, view) }); err != nil {
		return err
	}
	if inv.f.writeBaseline != "" {
		if err := ratchet.Write(inv.f.writeBaseline, res.Findings); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintln(out, stamped(report.Verdict(res)))
	return err
}

func writeFile(path string, write func(io.Writer) error) error {
	if path == "" {
		return nil
	}
	file, err := os.Create(path)
	if err != nil {
		return errors.Wrap(err, "create output")
	}
	if err := write(file); err != nil {
		file.Close()
		return err
	}
	return errors.Wrapf(file.Close(), "write %s", path)
}

func failed(f flags, res *model.Result) bool {
	if res.Ratchet == "" && !f.failOnAny {
		return false
	}
	return len(res.Failing()) > 0
}

// printError writes the CODEQUALITY ERROR line last, as the contract says:
// an error of several lines (a tool's output) goes above it, and the
// verdict keeps the first line.
func printError(w io.Writer, err error) {
	first, rest, _ := strings.Cut(err.Error(), "\n")
	if rest != "" {
		fmt.Fprintln(w, rest)
	}
	fmt.Fprintln(w, stamped("CODEQUALITY ERROR "+first))
}
