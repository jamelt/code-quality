package model

// Shell rule names; concepts shared with Go use the Go names.
const (
	RuleTopLevel   = "toplevel"
	RuleShellCheck = "shellcheck"
	RuleShfmt      = "shfmt"
	RuleParse      = "parse"
	RuleUnanalyzed = "unanalyzed"
)

// ShellRules are the shell-script rules in report order.
var ShellRules = []RuleInfo{
	{Name: RuleCognitive, Title: "Cognitive complexity", Column: true},
	{Name: RuleFunlen, Title: "Function length", Column: true},
	{Name: RuleNesting, Title: "Nesting depth (if, loops, case)", Column: true},
	{Name: RuleTopLevel, Title: "Logic outside functions (statements)"},
	{Name: RuleDuplicate, Title: "Duplicated blocks (lines)", Column: true},
	{Name: RuleEarlyReturn, Title: "Else after exit or return"},
	{Name: RuleSignature, Title: "Positional parameters"},
	{Name: RuleFlagParam, Title: "Flag parameters", Column: true},
	{Name: RuleShellCheck, Title: "ShellCheck", Column: true, Counted: true},
	{Name: RuleCommentedCode, Title: "Commented-out code (lines)", Column: true},
	{Name: RuleCommentDensity, Title: "Comment-heavy function bodies (comment lines)"},
	{Name: RuleRestateDoc, Title: "Comments that restate the function name"},
	{Name: RuleStepdown, Title: "Functions above their first caller"},
	{Name: RuleMnd, Title: "Magic numbers in comparisons", Counted: true},
	{Name: RuleMagicStrings, Title: "Strings that could be constants or enums"},
	{Name: RuleCondition, Title: "Complex conditions (&& and ||)"},
	{Name: RuleNegation, Title: "Negated conditions with an else"},
	{Name: RuleFileSize, Title: "Script size (lines of code)"},
	{Name: RuleNoiseComment, Title: "Noise comments (banners, end-of-block and change-log comments)", Counted: true},
	{Name: RuleShfmt, Title: "Not shfmt-formatted (lines)"},
	{Name: RuleParse, Title: "Scripts bash rejects"},
	{Name: RuleUnanalyzed, Title: "Scripts bash accepts but the analyzer cannot read"},
	{Name: RuleLLMSplit, Title: "LLM: suggested splits"},
	{Name: RuleLLMNaming, Title: "LLM: naming"},
	{Name: RuleLLMComments, Title: "LLM: comments"},
}
