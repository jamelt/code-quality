package model

// RustRules are the Rust rules in report order.
var RustRules = []RuleInfo{
	{Name: RuleCognitive, Title: "Cognitive complexity", Column: true},
	{Name: RuleCyclomatic, Title: "Cyclomatic complexity"},
	{Name: RuleFunlen, Title: "Function length", Column: true},
	{Name: RuleNesting, Title: "Nested ifs", Column: true},
	{Name: RuleDuplicate, Title: "Duplicated blocks (lines)", Column: true},
	{Name: RuleEarlyReturn, Title: "Else after an early exit"},
	{Name: RuleSignature, Title: "Function signatures"},
	{Name: RuleFlagParam, Title: "Flag parameters", Column: true},
	{Name: RuleImports, Title: "Denied imports"},
	{Name: RuleFileSize, Title: "File size (lines of code)"},
	{Name: RuleParse, Title: "Files the Rust parser cannot parse"},
}
