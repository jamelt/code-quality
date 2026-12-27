package config

import (
	"regexp"
	"sort"
	"strings"

	"github.com/pkg/errors"
)

// Frontend configures `codequality web`: where the front-end code is, what
// counts as a test, and its rules. Concepts shared with Go keep the Go rule
// names and prices, so both report on one scale.
type Frontend struct {
	// Projects are directories holding a package.json and node_modules,
	// relative to the root; the Node tools load from there.
	Projects []string `yaml:"projects"`
	// Exclude, Tests and Shared hold regexps on root-relative slash paths:
	// files left out, test files, and the shared code the reuse checks
	// offer as alternatives.
	Exclude []string `yaml:"exclude"`
	Tests   []string `yaml:"tests"`
	Shared  []string `yaml:"shared"`
	// Layout is the order of sections in <script setup> that viewlayout
	// checks; empty, the report only lists the orders in use.
	Layout []string `yaml:"layout"`
	Rules  WebRules `yaml:"rules"`
	// ProjectRules are the project's own ESLint rules, by name
	// (<namespace>/<rule>): the runner loads each module into its config
	// under that namespace, and their findings join the report and the
	// ratchet like the built-in rules.
	ProjectRules map[string]*ProjectRule `yaml:"project-rules"`

	exclude, tests, shared []*regexp.Regexp
}

// ProjectRule is one of the project's own ESLint rules.
type ProjectRule struct {
	// Module is the rule's file, relative to the front-end project; it
	// exports an ESLint rule (an object with create) as its default export.
	Module string `yaml:"module"`
	// Options follow the severity in the ESLint rule entry.
	Options []any `yaml:"options"`
	// Enabled is true unless set to false.
	Enabled         *bool    `yaml:"enabled"`
	ReportOnly      bool     `yaml:"report-only"`
	Tests           bool     `yaml:"tests"`
	ReportOnlyTests bool     `yaml:"report-only-tests"`
	Exclude         []string `yaml:"exclude"`
	// Files are ESLint globs relative to the front-end project that limit
	// the rule to the files they match; none means every front-end file,
	// .tsx and .jsx included.
	Files []string `yaml:"files"`
	// Minutes prices a finding; 0 means DefaultProjectMinutes.
	Minutes float64 `yaml:"minutes"`
}

// DefaultProjectMinutes prices a project rule's finding when it sets none.
const DefaultProjectMinutes = 5

// ExemptSuffix names the report-only rule that holds a project rule's
// exempted findings (acme/style-tokens:exempt): kept apart, an exemption
// never makes the rule's own ratchet group worse.
const ExemptSuffix = ":exempt"

// projectRuleName is <namespace>/<rule>, lower case.
var projectRuleName = regexp.MustCompile(`^[a-z][a-z0-9-]*/[a-z][a-z0-9-]*$`)

// reservedNamespaces are the plugin names the runner's own config uses.
var reservedNamespaces = map[string]bool{"q": true, "vue": true, "ts": true, "core": true}

// rule is the project rule's settings as a rule block.
func (p *ProjectRule) rule() Rule {
	minutes := p.Minutes
	if minutes == 0 {
		minutes = DefaultProjectMinutes
	}
	return Rule{
		Enabled: p.Enabled == nil || *p.Enabled, ReportOnly: p.ReportOnly, Tests: p.Tests,
		ReportOnlyTests: p.ReportOnlyTests, Exclude: p.Exclude, Minutes: minutes,
	}
}

// WebRules holds one block per front-end rule.
type WebRules struct {
	Gocognit       Rule `yaml:"gocognit"`
	Gocyclo        Rule `yaml:"gocyclo"`
	Funlen         Rule `yaml:"funlen"`
	Nestif         Rule `yaml:"nestif"`
	Signature      Rule `yaml:"signature"`
	EarlyReturn    Rule `yaml:"earlyreturn"`
	FlagParam      Rule `yaml:"flagparam"`
	CommentedCode  Rule `yaml:"commentedcode"`
	Dupl           Rule `yaml:"dupl"`
	RestateDoc     Rule `yaml:"restatedoc"`
	CommentDensity Rule `yaml:"commentdensity"`
	Stepdown       Rule `yaml:"stepdown"`
	Mnd            Rule `yaml:"mnd"`
	MagicStrings   Rule `yaml:"magicstrings"`
	Swallowed      Rule `yaml:"swallowed"`
	Condition      Rule `yaml:"condition"`
	Negation       Rule `yaml:"negation"`
	FileSize       Rule `yaml:"filesize"`
	TypeSize       Rule `yaml:"typesize"`
	NoiseComment   Rule `yaml:"noisecomment"`
	Deadcode       Rule `yaml:"deadcode"`
	NoAny          Rule `yaml:"noany"`
	Naming         Rule `yaml:"naming"`
	APIStyle       Rule `yaml:"apistyle"`
	BlockLang      Rule `yaml:"blocklang"`
	ScopedStyle    Rule `yaml:"scopedstyle"`
	Filename       Rule `yaml:"filename"`
	Props          Rule `yaml:"props"`
	Emits          Rule `yaml:"emits"`
	ComponentSize  Rule `yaml:"componentsize"`
	TemplateSize   Rule `yaml:"templatesize"`
	TemplateDepth  Rule `yaml:"templatedepth"`
	TemplateClones Rule `yaml:"templateclones"`
	ViewLayout     Rule `yaml:"viewlayout"`

	// project holds the project rules and their :exempt rules, by name.
	project map[string]*Rule
}

func defaultFrontend() Frontend {
	return Frontend{
		Exclude: []string{`(^|/)dist/`, `\.d\.ts$`},
		Tests:   []string{`\.(spec|test)\.[jt]s$`},
		Rules: WebRules{
			// Tests meet the same standard, report-only there for now.
			Gocognit:       Rule{Enabled: true, Tests: true, ReportOnlyTests: true, MinComplexity: 15, Minutes: 10, PerUnit: 2},
			Gocyclo:        Rule{Enabled: true, Tests: true, ReportOnly: true, MinComplexity: 15, Minutes: 5, PerUnit: 1},
			Funlen:         Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Lines: 60, Statements: 40, Minutes: 10, PerUnit: 0.5},
			Nestif:         Rule{Enabled: true, Tests: true, MinComplexity: 4, Minutes: 10, PerUnit: 3},
			Signature:      Rule{Enabled: true, Tests: true, ReportOnlyTests: true, MaxParams: 3, Minutes: 10, PerUnit: 5},
			EarlyReturn:    Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Minutes: 2},
			FlagParam:      Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Minutes: 15},
			CommentedCode:  Rule{Enabled: true, Tests: true, Minutes: 2, PerUnit: 0.2},
			Dupl:           Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Threshold: 80, Minutes: 15, PerUnit: 0.5},
			RestateDoc:     Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 1},
			CommentDensity: Rule{Enabled: true, Tests: true, ReportOnly: true, MaxComments: 6, Minutes: 10, PerUnit: 1},
			Stepdown:       Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 2},
			Mnd:            Rule{Enabled: true, ReportOnly: true, Minutes: 2},
			MagicStrings:   Rule{Enabled: true, ReportOnly: true, Minutes: 2, MinOccurrences: 3},
			Swallowed:      Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 10},
			Condition:      Rule{Enabled: true, Tests: true, ReportOnly: true, MaxOperators: 3, Minutes: 5, PerUnit: 1},
			Negation:       Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 2},
			FileSize:       Rule{Enabled: true, Tests: true, ReportOnly: true, Lines: 500, Minutes: 30, PerUnit: 0.1},
			TypeSize:       Rule{Enabled: true, ReportOnly: true, MaxMethods: 20, Minutes: 30, PerUnit: 2},
			NoiseComment:   Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 1},
			Deadcode:       Rule{Enabled: false, ReportOnly: true, Minutes: 5, PerUnit: 0.2},
			NoAny:          Rule{Enabled: true, Minutes: 5},
			Naming:         Rule{Enabled: true, Minutes: 2},
			APIStyle:       Rule{Enabled: true, Minutes: 60},
			BlockLang:      Rule{Enabled: true, Script: "ts", Minutes: 20}, // template and style: any language unless set
			ScopedStyle:    Rule{Enabled: true, ReportOnly: true, Minutes: 5},
			Filename:       Rule{Enabled: true, Tests: true, Minutes: 5},
			Props:          Rule{Enabled: true, MaxProps: 8, Minutes: 10, PerUnit: 5},
			Emits:          Rule{Enabled: false, ReportOnly: true, Minutes: 2},
			ComponentSize:  Rule{Enabled: true, ReportOnly: true, Lines: 200, Minutes: 30, PerUnit: 0.1},
			TemplateSize:   Rule{Enabled: true, Lines: 120, Minutes: 15, PerUnit: 0.5},
			TemplateDepth:  Rule{Enabled: true, MaxDepth: 10, Minutes: 10, PerUnit: 3},
			TemplateClones: Rule{Enabled: true, Lines: 8, Minutes: 20, PerUnit: 0.5},
			ViewLayout:     Rule{Enabled: true, ReportOnly: true, Minutes: 10},
		},
	}
}

// Frontend

// Excluded reports whether the root-relative path is out of scope for web.
func (f *Frontend) Excluded(rel string) bool {
	return matchAny(f.exclude, rel)
}

// IsTest reports whether the file at rel is a test.
func (f *Frontend) IsTest(rel string) bool {
	return matchAny(f.tests, rel)
}

// IsShared reports whether the file at rel is shared code for reuse checks.
func (f *Frontend) IsShared(rel string) bool {
	return matchAny(f.shared, rel)
}

func (f *Frontend) compile() error {
	var err error
	if f.exclude, err = compileAll(f.Exclude); err != nil {
		return errors.Wrap(err, "exclude")
	}
	if f.tests, err = compileAll(f.Tests); err != nil {
		return errors.Wrap(err, "tests")
	}
	if f.shared, err = compileAll(f.Shared); err != nil {
		return errors.Wrap(err, "shared")
	}
	if err := f.Rules.setProject(f.ProjectRules); err != nil {
		return err
	}
	for name, r := range f.Rules.byName() {
		if err := r.compile(); err != nil {
			return errors.Wrapf(err, "rules.%s", name)
		}
	}
	return nil
}

// WebRules

// ProjectNames lists the enabled project rules (not their :exempt rules),
// sorted.
func (rs *WebRules) ProjectNames() []string {
	var out []string
	for name, r := range rs.project {
		if r.Enabled && !strings.HasSuffix(name, ExemptSuffix) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func (rs *WebRules) setProject(prs map[string]*ProjectRule) error {
	rs.project = map[string]*Rule{}
	for name, p := range prs {
		if err := checkProjectRule(name, p); err != nil {
			return err
		}
		r := p.rule()
		rs.project[name] = &r
		rs.project[name+ExemptSuffix] = &Rule{Enabled: r.Enabled, ReportOnly: true, Tests: r.Tests}
	}
	return nil
}

func checkProjectRule(name string, p *ProjectRule) error {
	if !projectRuleName.MatchString(name) {
		return errors.Errorf("project-rules.%s: name it <namespace>/<rule> in lower case, such as acme/style-tokens", name)
	}
	if ns, _, _ := strings.Cut(name, "/"); reservedNamespaces[ns] {
		return errors.Errorf("project-rules.%s: namespace %q is the runner's own; pick another", name, ns)
	}
	if p == nil || p.Module == "" {
		return errors.Errorf("project-rules.%s: module is required", name)
	}
	for _, g := range p.Files {
		if g == "" || strings.HasPrefix(g, "/") || strings.HasPrefix(g, "../") {
			return errors.Errorf("project-rules.%s: files: %q must be a glob inside the project, such as src/**/*.tsx", name, g)
		}
	}
	return nil
}

// IsProject reports whether name is a project rule or its :exempt rule.
func (rs *WebRules) IsProject(name string) bool {
	return rs.project[name] != nil
}

// Gates reports whether findings of the named rule can fail a run.
func (rs *WebRules) Gates(name string) bool {
	r := rs.Get(name)
	return r != nil && !r.ReportOnly
}

// Get returns the settings of the named rule, or nil for an unknown name.
func (rs *WebRules) Get(name string) *Rule {
	return rs.byName()[name]
}

func (rs *WebRules) byName() map[string]*Rule {
	out := map[string]*Rule{
		"gocognit": &rs.Gocognit, "gocyclo": &rs.Gocyclo, "funlen": &rs.Funlen, "nestif": &rs.Nestif,
		"signature": &rs.Signature, "earlyreturn": &rs.EarlyReturn, "flagparam": &rs.FlagParam,
		"commentedcode": &rs.CommentedCode, "dupl": &rs.Dupl, "restatedoc": &rs.RestateDoc,
		"commentdensity": &rs.CommentDensity, "stepdown": &rs.Stepdown, "deadcode": &rs.Deadcode,
		"mnd": &rs.Mnd, "magicstrings": &rs.MagicStrings, "swallowed": &rs.Swallowed, "condition": &rs.Condition, "negation": &rs.Negation,
		"filesize": &rs.FileSize, "typesize": &rs.TypeSize, "noisecomment": &rs.NoiseComment, "noany": &rs.NoAny,
		"naming": &rs.Naming, "apistyle": &rs.APIStyle, "blocklang": &rs.BlockLang,
		"scopedstyle": &rs.ScopedStyle, "filename": &rs.Filename, "props": &rs.Props, "emits": &rs.Emits,
		"componentsize": &rs.ComponentSize, "templatesize": &rs.TemplateSize,
		"templatedepth": &rs.TemplateDepth, "templateclones": &rs.TemplateClones, "viewlayout": &rs.ViewLayout,
	}
	for name, r := range rs.project {
		out[name] = r
	}
	return out
}
