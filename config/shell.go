package config

import "github.com/pkg/errors"

// Shell configures `codequality bash`. Concepts shared with Go keep the Go
// rule names and prices, so all languages report on one scale.
type Shell struct {
	// Guards are commands that end an error guard such as cmd || exit 1.
	// A guard is the shell's early return, so it adds no complexity.
	Guards     []string   `yaml:"guards"`
	Shfmt      ShellFmt   `yaml:"shfmt"`
	ShellCheck ShellCheck `yaml:"shellcheck"`
	Rules      ShellRules `yaml:"rules"`
}

// ShellFmt holds the shfmt options the shfmt rule checks against; the
// hint it prints runs shfmt with the same flags.
type ShellFmt struct {
	Indent       int  `yaml:"indent"`         // spaces; 0 means tabs (-i)
	BinaryNext   bool `yaml:"binary-next"`    // && and | may start a line (-bn)
	CaseIndent   bool `yaml:"case-indent"`    // indent case items (-ci)
	SpaceRedirs  bool `yaml:"space-redirs"`   // space after > and < (-sr)
	FuncNextLine bool `yaml:"func-next-line"` // { of a function on its own line (-fn)
}

// ShellCheck sets how the shellcheck binary runs.
type ShellCheck struct {
	// Severity is the lowest level reported: error, warning, info or style.
	Severity string `yaml:"severity"`
	// Enable lists optional checks (shellcheck --list-optional).
	Enable []string `yaml:"enable"`
	// Disable lists SC codes never reported, such as SC1091.
	Disable []string `yaml:"disable"`
}

// ShellRules holds one block per shell rule.
type ShellRules struct {
	Gocognit       Rule `yaml:"gocognit"`
	Funlen         Rule `yaml:"funlen"`
	Nestif         Rule `yaml:"nestif"`
	TopLevel       Rule `yaml:"toplevel"`
	CommentDensity Rule `yaml:"commentdensity"`
	CommentedCode  Rule `yaml:"commentedcode"`
	Shfmt          Rule `yaml:"shfmt"`
	ShellCheck     Rule `yaml:"shellcheck"`
	Dupl           Rule `yaml:"dupl"`
	Parse          Rule `yaml:"parse"`
	Unanalyzed     Rule `yaml:"unanalyzed"`
	EarlyReturn    Rule `yaml:"earlyreturn"`
	Signature      Rule `yaml:"signature"`
	FlagParam      Rule `yaml:"flagparam"`
	RestateDoc     Rule `yaml:"restatedoc"`
	Stepdown       Rule `yaml:"stepdown"`
	Mnd            Rule `yaml:"mnd"`
	MagicStrings   Rule `yaml:"magicstrings"`
	Condition      Rule `yaml:"condition"`
	Negation       Rule `yaml:"negation"`
	FileSize       Rule `yaml:"filesize"`
	NoiseComment   Rule `yaml:"noisecomment"`
}

func defaultShell() Shell {
	return Shell{
		Guards:     []string{"exit", "return", "die", "fail", "fatal", "error", "abort", "usage", "logFatal"},
		Shfmt:      ShellFmt{Indent: 2, BinaryNext: true, CaseIndent: true},
		ShellCheck: ShellCheck{Severity: "info", Disable: []string{"SC1091"}},
		Rules: ShellRules{
			Gocognit:       Rule{Enabled: true, MinComplexity: 15, Minutes: 10, PerUnit: 1},
			Funlen:         Rule{Enabled: true, Lines: 60, Statements: 40, IgnoreComments: true, Minutes: 10, PerUnit: 0.5},
			Nestif:         Rule{Enabled: true, MinComplexity: 4, Minutes: 10, PerUnit: 3},
			TopLevel:       Rule{Enabled: true, ReportOnly: true, Statements: 15, Minutes: 10, PerUnit: 0.5},
			CommentDensity: Rule{Enabled: true, ReportOnly: true, MaxComments: 6, Minutes: 10, PerUnit: 1},
			CommentedCode:  Rule{Enabled: true, Minutes: 2, PerUnit: 0.2},
			Shfmt:          Rule{Enabled: true, Minutes: 1},
			ShellCheck:     Rule{Enabled: true, Minutes: 5},
			Dupl:           Rule{Enabled: true, Threshold: 50, Minutes: 15, PerUnit: 0.5},
			Parse:          Rule{Enabled: true, Minutes: 30},
			Unanalyzed:     Rule{Enabled: true, ReportOnly: true, Minutes: 5},
			EarlyReturn:    Rule{Enabled: true, Minutes: 2},
			Signature:      Rule{Enabled: true, MaxParams: 3, Minutes: 10, PerUnit: 5},
			FlagParam:      Rule{Enabled: true, Minutes: 15},
			RestateDoc:     Rule{Enabled: true, ReportOnly: true, Minutes: 1},
			Stepdown:       Rule{Enabled: true, ReportOnly: true, Minutes: 2},
			Mnd:            Rule{Enabled: true, ReportOnly: true, Minutes: 2}, // numbers compared, as ruff's PLR2004
			MagicStrings:   Rule{Enabled: true, ReportOnly: true, Minutes: 2, MinOccurrences: 3},
			Condition:      Rule{Enabled: true, ReportOnly: true, MaxOperators: 3, Minutes: 5, PerUnit: 1},
			Negation:       Rule{Enabled: true, ReportOnly: true, Minutes: 2},
			FileSize:       Rule{Enabled: true, ReportOnly: true, Lines: 500, Minutes: 30, PerUnit: 0.1},
			NoiseComment:   Rule{Enabled: true, ReportOnly: true, Minutes: 1},
		},
	}
}

// ShellRules

// Gates reports whether findings of the named rule can fail a run.
func (rs *ShellRules) Gates(name string) bool {
	r := rs.Get(name)
	return r != nil && !r.ReportOnly
}

// Get returns the settings of the named rule, or nil for an unknown name.
func (rs *ShellRules) Get(name string) *Rule {
	return rs.byName()[name]
}

func (rs *ShellRules) byName() map[string]*Rule {
	return map[string]*Rule{
		"gocognit": &rs.Gocognit, "funlen": &rs.Funlen, "nestif": &rs.Nestif,
		"toplevel": &rs.TopLevel, "commentdensity": &rs.CommentDensity,
		"commentedcode": &rs.CommentedCode, "shfmt": &rs.Shfmt,
		"shellcheck": &rs.ShellCheck, "dupl": &rs.Dupl, "parse": &rs.Parse,
		"unanalyzed": &rs.Unanalyzed, "earlyreturn": &rs.EarlyReturn, "signature": &rs.Signature,
		"flagparam": &rs.FlagParam, "restatedoc": &rs.RestateDoc, "stepdown": &rs.Stepdown,
		"mnd": &rs.Mnd, "magicstrings": &rs.MagicStrings, "condition": &rs.Condition, "negation": &rs.Negation, "filesize": &rs.FileSize,
		"noisecomment": &rs.NoiseComment,
	}
}

func (s *Shell) compile() error {
	for name, r := range s.Rules.byName() {
		if err := r.compile(); err != nil {
			return errors.Wrapf(err, "shell.rules.%s", name)
		}
	}
	return nil
}
