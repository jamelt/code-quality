package model

// Rule names, shared by every language.
const (
	RuleCognitive      = "gocognit"
	RuleCyclomatic     = "gocyclo"
	RuleFunlen         = "funlen"
	RuleNesting        = "nestif"
	RuleDuplicate      = "dupl"
	RuleCohesion       = "cohesion"
	RulePassthrough    = "passthrough"
	RuleEarlyReturn    = "earlyreturn"
	RuleSignature      = "signature"
	RuleNamedResults   = "namedresults"
	RuleFlagParam      = "flagparam"
	RuleCommentedCode  = "commentedcode"
	RuleTestAssert     = "testassert"
	RuleImports        = "imports"
	RuleInit           = "init"
	RuleSetter         = "setter"
	RuleFuncFields     = "funcfields"
	RuleRestateDoc     = "restatedoc"
	RuleCommentDensity = "commentdensity"
	RuleDeadcode       = "deadcode"
	RuleStepdown       = "stepdown"
	RuleMnd            = "mnd"
	RuleMagicStrings   = "magicstrings"
	RuleSwallowed      = "swallowed"
	RuleCondition      = "condition"
	RuleNegation       = "negation"
	RuleFileSize       = "filesize"
	RuleTypeSize       = "typesize"
	RuleNoiseComment   = "noisecomment"

	// Slow-path rules: the model's advice, report-only and never priced.
	RuleLLMNaming   = "llm-naming"
	RuleLLMComments = "llm-comments"
	RuleLLMReuse    = "llm-reuse"
	RuleLLMSplit    = "llm-split"
)

// RuleInfo tells the report how to show a rule.
type RuleInfo struct {
	Name  string
	Title string
	// Column gives the rule its own column in the package table.
	Column bool
	// Counted rules flag occurrences (one per call, say): the report folds
	// them to one row per function, and they never rank functions.
	Counted bool
}

// GoRules are the Go rules in report order.
var GoRules = []RuleInfo{
	{Name: RuleCognitive, Title: "Cognitive complexity", Column: true},
	{Name: RuleCyclomatic, Title: "Cyclomatic complexity"},
	{Name: RuleFunlen, Title: "Function length", Column: true},
	{Name: RuleNesting, Title: "Nested ifs", Column: true},
	{Name: RuleDuplicate, Title: "Duplicated blocks (lines)", Column: true},
	{Name: RuleCohesion, Title: "Types doing unrelated jobs (method groups)"},
	{Name: RulePassthrough, Title: "Pass-through layers (forwarding methods)"},
	{Name: RuleEarlyReturn, Title: "Else that should be an early return"},
	{Name: RuleSignature, Title: "Function signatures"},
	{Name: RuleNamedResults, Title: "Named results"},
	{Name: RuleFlagParam, Title: "Flag parameters", Column: true},
	{Name: RuleCommentedCode, Title: "Commented-out code (lines)", Column: true},
	{Name: RuleTestAssert, Title: "Plain testing assertions", Column: true, Counted: true},
	{Name: RuleImports, Title: "Denied imports"},
	{Name: RuleInit, Title: "Risky operations in Go init functions"},
	{Name: RuleSetter, Title: "Setter injection"},
	{Name: RuleFuncFields, Title: "Function fields in dependency structs"},
	{Name: RuleRestateDoc, Title: "Doc comments that restate the name"},
	{Name: RuleCommentDensity, Title: "Comment-heavy function bodies (comment lines)"},
	{Name: RuleStepdown, Title: "Functions above their first caller"},
	{Name: RuleMnd, Title: "Magic numbers", Counted: true},
	{Name: RuleMagicStrings, Title: "Strings that could be constants or enums"},
	{Name: RuleSwallowed, Title: "Swallowed errors"},
	{Name: RuleCondition, Title: "Complex conditions (boolean operators)"},
	{Name: RuleNegation, Title: "Negated conditions and double negatives", Counted: true},
	{Name: RuleFileSize, Title: "File size (lines of code)"},
	{Name: RuleTypeSize, Title: "Type size (methods)"},
	{Name: RuleNoiseComment, Title: "Noise comments (banners, closing-brace and change-log comments)", Counted: true},
	{Name: RuleDeadcode, Title: "Unreachable functions"},
	{Name: RuleLLMReuse, Title: "LLM: re-implemented shared helpers"},
	{Name: RuleLLMSplit, Title: "LLM: suggested splits"},
	{Name: RuleLLMNaming, Title: "LLM: naming"},
	{Name: RuleLLMComments, Title: "LLM: comments"},
}
