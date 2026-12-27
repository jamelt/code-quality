package model

// Front-end rule names; concepts shared with Go use the Go names above.
const (
	RuleNoAny          = "noany"
	RuleNaming         = "naming"
	RuleAPIStyle       = "apistyle"
	RuleBlockLang      = "blocklang"
	RuleScopedStyle    = "scopedstyle"
	RuleFilename       = "filename"
	RuleProps          = "props"
	RuleEmits          = "emits"
	RuleComponentSize  = "componentsize"
	RuleTemplateSize   = "templatesize"
	RuleTemplateDepth  = "templatedepth"
	RuleTemplateClones = "templateclones"
	RuleViewLayout     = "viewlayout"

	RuleLLMLayout = "llm-layout"
)

// WebRules are the front-end rules in report order.
var WebRules = []RuleInfo{
	{Name: RuleCognitive, Title: "Cognitive complexity", Column: true},
	{Name: RuleCyclomatic, Title: "Cyclomatic complexity"},
	{Name: RuleFunlen, Title: "Function length", Column: true},
	{Name: RuleNesting, Title: "Nested blocks"},
	{Name: RuleTemplateSize, Title: "Template size (lines)", Column: true},
	{Name: RuleTemplateDepth, Title: "Template nesting depth"},
	{Name: RuleTemplateClones, Title: "Repeated template markup (lines): extract a component", Column: true},
	{Name: RuleDuplicate, Title: "Duplicated blocks (lines)", Column: true},
	{Name: RuleComponentSize, Title: "Component size (lines)"},
	{Name: RuleProps, Title: "Props per component"},
	{Name: RuleAPIStyle, Title: "Options API instead of <script setup>", Column: true},
	{Name: RuleBlockLang, Title: "Block languages (lang attributes)"},
	{Name: RuleScopedStyle, Title: "Unscoped styles"},
	{Name: RuleNoAny, Title: "Explicit any", Column: true, Counted: true},
	{Name: RuleNaming, Title: "Naming convention", Counted: true},
	{Name: RuleFilename, Title: "File names"},
	{Name: RuleEmits, Title: "Event names not in past tense"},
	{Name: RuleViewLayout, Title: "View layout (section order in <script setup>)"},
	{Name: RuleEarlyReturn, Title: "Else that should be an early return"},
	{Name: RuleSignature, Title: "Function signatures"},
	{Name: RuleFlagParam, Title: "Flag parameters"},
	{Name: RuleCommentedCode, Title: "Commented-out code (lines)"},
	{Name: RuleRestateDoc, Title: "Doc comments that restate the name"},
	{Name: RuleCommentDensity, Title: "Comment-heavy function bodies (comment lines)"},
	{Name: RuleStepdown, Title: "Functions above their first caller"},
	{Name: RuleMnd, Title: "Magic numbers", Counted: true},
	{Name: RuleMagicStrings, Title: "Strings that could be constants or enums"},
	{Name: RuleSwallowed, Title: "Swallowed errors"},
	{Name: RuleCondition, Title: "Complex conditions (boolean operators)"},
	{Name: RuleNegation, Title: "Negated conditions and double negatives", Counted: true},
	{Name: RuleFileSize, Title: "File size (lines of code; components use componentsize)"},
	{Name: RuleTypeSize, Title: "Class size (methods)"},
	{Name: RuleNoiseComment, Title: "Noise comments (banners, end-of-block and change-log comments)", Counted: true},
	{Name: RuleDeadcode, Title: "Unused files, exports and dependencies"},
	{Name: RuleLLMSplit, Title: "LLM: template regions to extract as components"},
	{Name: RuleLLMReuse, Title: "LLM: re-implemented shared components and composables"},
	{Name: RuleLLMNaming, Title: "LLM: naming"},
	{Name: RuleLLMLayout, Title: "LLM: view layout"},
}
