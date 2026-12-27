package config

// BaseRules are the rules Go and Java both have, one block per rule; each
// language embeds them and adds its own. No language builds on another.
type BaseRules struct {
	Gocognit       Rule `yaml:"gocognit"`
	Gocyclo        Rule `yaml:"gocyclo"`
	Funlen         Rule `yaml:"funlen"`
	Nestif         Rule `yaml:"nestif"`
	Dupl           Rule `yaml:"dupl"`
	Cohesion       Rule `yaml:"cohesion"`
	Passthrough    Rule `yaml:"passthrough"`
	EarlyReturn    Rule `yaml:"earlyreturn"`
	Signature      Rule `yaml:"signature"`
	FlagParam      Rule `yaml:"flagparam"`
	CommentedCode  Rule `yaml:"commentedcode"`
	TestAssert     Rule `yaml:"testassert"`
	Imports        Rule `yaml:"imports"`
	Init           Rule `yaml:"init"`
	Setter         Rule `yaml:"setter"`
	FuncFields     Rule `yaml:"funcfields"`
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
}

// dependencyNames are the type names that mark a collaborator a type should
// be given by its constructor.
const dependencyNames = "Service|Client|Store|Repo|Repository|Manager|Provider|Factory|Handler|Logger|Runner|Driver|Backend|Executor|Engine|Docker|DB|Conn|Pool"

// baseRules are the shared rules' defaults; what a language decides
// differently it sets itself.
func baseRules() BaseRules {
	return BaseRules{
		// Tests meet the same standard, report-only there for now.
		Gocognit: Rule{Enabled: true, Tests: true, ReportOnlyTests: true, MinComplexity: 15, Minutes: 10, PerUnit: 2},
		Gocyclo:  Rule{Enabled: true, Tests: true, ReportOnly: true, MinComplexity: 15, Minutes: 5, PerUnit: 1},
		// golangci-lint v1.64 inverts its ignore-comments flag; not counting
		// comment lines is what the setting means.
		Funlen:        Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Lines: 60, Statements: 40, IgnoreComments: true, Minutes: 10, PerUnit: 0.5},
		Nestif:        Rule{Enabled: true, Tests: true, MinComplexity: 4, Minutes: 10, PerUnit: 3}, // tests are checked too
		Dupl:          Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Threshold: 80, Minutes: 15, PerUnit: 0.5},
		Cohesion:      Rule{Enabled: true, ReportOnly: true, MinMethods: 4, Minutes: 60, PerUnit: 30},
		Passthrough:   Rule{Enabled: true, Minutes: 30, PerUnit: 5},
		EarlyReturn:   Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Minutes: 2},
		Signature:     Rule{Enabled: true, Tests: true, ReportOnlyTests: true, MaxParams: 3, Minutes: 10, PerUnit: 5},
		FlagParam:     Rule{Enabled: true, Tests: true, ReportOnlyTests: true, Minutes: 15},
		CommentedCode: Rule{Enabled: true, Tests: true, Minutes: 2, PerUnit: 0.2},
		TestAssert:    Rule{Enabled: true, Minutes: 1},
		Imports:       Rule{Enabled: true, Minutes: 15},
		Init:          Rule{Enabled: true, Tests: true, ReportOnly: true},
		Setter: Rule{
			Enabled: true, Minutes: 20,
		},
		FuncFields:     Rule{Enabled: true, StructSuffix: "Deps", Minutes: 15},
		RestateDoc:     Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 1},
		CommentDensity: Rule{Enabled: true, Tests: true, ReportOnly: true, MaxComments: 6, Minutes: 10, PerUnit: 1},
		Stepdown:       Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 2},
		Mnd:            Rule{Enabled: true, ReportOnly: true, Minutes: 2}, // go-mnd skips tests itself
		MagicStrings:   Rule{Enabled: true, ReportOnly: true, Minutes: 2, MinOccurrences: 3},
		Swallowed:      Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 10},
		Condition:      Rule{Enabled: true, Tests: true, ReportOnly: true, MaxOperators: 3, Minutes: 5, PerUnit: 1},
		Negation:       Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 2},
		FileSize:       Rule{Enabled: true, Tests: true, ReportOnly: true, Lines: 500, Minutes: 30, PerUnit: 0.1},
		TypeSize:       Rule{Enabled: true, ReportOnly: true, MaxMethods: 20, Minutes: 30, PerUnit: 2},
		NoiseComment:   Rule{Enabled: true, Tests: true, ReportOnly: true, Minutes: 1},
		Deadcode:       Rule{Enabled: false, Minutes: 5, PerUnit: 0.2},
	}
}

// BaseRules

func (rs *BaseRules) byName() map[string]*Rule {
	return map[string]*Rule{
		"gocognit": &rs.Gocognit, "gocyclo": &rs.Gocyclo, "funlen": &rs.Funlen,
		"nestif": &rs.Nestif, "dupl": &rs.Dupl, "cohesion": &rs.Cohesion, "passthrough": &rs.Passthrough,
		"earlyreturn": &rs.EarlyReturn, "signature": &rs.Signature, "flagparam": &rs.FlagParam,
		"commentedcode": &rs.CommentedCode, "testassert": &rs.TestAssert, "imports": &rs.Imports,
		"init": &rs.Init, "setter": &rs.Setter, "funcfields": &rs.FuncFields, "restatedoc": &rs.RestateDoc,
		"commentdensity": &rs.CommentDensity, "stepdown": &rs.Stepdown, "deadcode": &rs.Deadcode,
		"mnd": &rs.Mnd, "magicstrings": &rs.MagicStrings, "swallowed": &rs.Swallowed,
		"condition": &rs.Condition, "negation": &rs.Negation, "filesize": &rs.FileSize,
		"typesize": &rs.TypeSize, "noisecomment": &rs.NoiseComment,
	}
}
