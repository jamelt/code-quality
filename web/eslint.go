package web

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"codequality/base"

	"github.com/pkg/errors"

	"codequality/config"
	"codequality/model"
)

// engineRules are the rules the ESLint runner implements, with the settings
// it needs from each.
var engineRules = map[string]func(r *config.Rule) any{
	model.RuleCognitive:      func(r *config.Rule) any { return map[string]int{"limit": r.MinComplexity} },
	model.RuleCyclomatic:     func(r *config.Rule) any { return map[string]int{"limit": r.MinComplexity} },
	model.RuleFunlen:         func(r *config.Rule) any { return map[string]int{"lines": r.Lines, "statements": r.Statements} },
	model.RuleNesting:        func(r *config.Rule) any { return map[string]int{"limit": r.MinComplexity} },
	model.RuleSignature:      func(r *config.Rule) any { return map[string]int{"limit": r.MaxParams} },
	model.RuleProps:          func(r *config.Rule) any { return map[string]int{"limit": r.MaxProps} },
	model.RuleCommentDensity: func(r *config.Rule) any { return map[string]int{"limit": r.MaxComments} },
	model.RuleBlockLang: func(r *config.Rule) any {
		return map[string]string{"script": r.Script, "template": r.Template, "style": r.Style}
	},
	model.RuleEmits:         func(r *config.Rule) any { return map[string][]string{"allow": r.Allow} },
	model.RuleEarlyReturn:   noSettings,
	model.RuleCommentedCode: noSettings,
	model.RuleNoAny:         noSettings,
	model.RuleNaming:        noSettings,
	model.RuleAPIStyle:      noSettings,
	model.RuleScopedStyle:   noSettings,
	model.RuleFlagParam:     noSettings,
	model.RuleRestateDoc:    noSettings,
	model.RuleStepdown:      noSettings,
	model.RuleMnd:           noSettings,
	model.RuleMagicStrings: func(r *config.Rule) any {
		return map[string]any{"minimum": max(2, r.MinOccurrences), "allow": r.Allow}
	},
	model.RuleSwallowed: noSettings,
	model.RuleNegation:  noSettings,
	model.RuleCondition: func(r *config.Rule) any { return map[string]int{"limit": r.MaxOperators} },
	model.RuleTypeSize:  func(r *config.Rule) any { return map[string]int{"limit": r.MaxMethods} },
	model.RuleFileSize:  func(r *config.Rule) any { return map[string]int{"lines": r.Lines} },
}

// metricMessages are the Go checker's messages for rules shared by name.
var metricMessages = map[string]func(value, limit int) string{
	model.RuleCondition: base.ConditionMessage,
	model.RuleTypeSize:  base.TypeSizeMessage,
	model.RuleFileSize:  base.FileSizeMessage,
	model.RuleCommentedCode: func(lines, _ int) string {
		return fmt.Sprintf("%d lines of commented-out code; delete them", lines)
	},
}

// eslintMagic is no-magic-numbers' report.
var eslintMagic = regexp.MustCompile(`^No magic number: (.+)\.$`)

func noSettings(*config.Rule) any { return struct{}{} }

// messages restate metric findings in the Go checker's words, with this
// tool's limits rather than the engine's.
var messages = map[string]string{
	model.RuleCognitive:  "cognitive complexity %d (> %d)",
	model.RuleCyclomatic: "cyclomatic complexity %d (> %d)",
	model.RuleNesting:    "blocks nested %d deep (>= %d)",
	model.RuleSignature:  "%d parameters (> %d); make it a method on the class or module that owns this data, pass a type that already models it, or split the function (an options object only for optional settings, not a bag of required arguments)",
	model.RuleProps:      "%d props (> %d); split the component",
}

// lintRules is the runner's rule settings: every enabled engine rule.
func lintRules(rules *config.WebRules) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for name, settings := range engineRules {
		r := rules.Get(name)
		if r == nil || !r.Enabled {
			continue
		}
		data, _ := json.Marshal(settings(r)) // maps of ints and strings always encode
		out[name] = data
	}
	return out
}

// lintFindings turns the runner's results into findings, keeping those whose
// rule applies to the file, and folds Options API reports into one per file.
func lintFindings(out *lintOutput, byAbs map[string]*File, rules *config.WebRules) []model.Finding {
	var fs []model.Finding
	for _, lf := range out.Files {
		f := byAbs[lf.File]
		if f == nil {
			continue
		}
		var api, mine []model.Finding
		for _, r := range lf.Findings {
			if !f.reads(rules, r.Rule) {
				continue
			}
			fd, keep := placed(f, newFinding(f, r))
			switch {
			case !keep:
			case fd.Rule == model.RuleAPIStyle:
				api = append(api, fd)
			default:
				mine = append(mine, fd)
			}
		}
		mine = append(mine, foldAPIStyle(api)...)
		if f.reads(rules, model.RuleNoiseComment) {
			mine = append(mine, noiseFindings(f, lf)...)
		}
		fs = append(fs, fileComments{f, lf}.exempt(rules, mine)...)
	}
	return fs
}

// projectRuleSpec is one project rule as the runner loads it.
type projectRuleSpec struct {
	Name    string `json:"name"`
	Module  string `json:"module"` // absolute
	Options []any  `json:"options"`
	// Files are its globs relative to the lint directory; none means every
	// front-end file.
	Files []string `json:"files"`
}

// projectRoot is a front-end project: the repository root and the project's
// directory relative to it.
type projectRoot struct {
	root, project string
}

// projectRules are the enabled project rules of the front-end project p,
// with their modules' absolute paths and their globs relative to the root.
func projectRules(p projectRoot, fe *config.Frontend) ([]projectRuleSpec, error) {
	projectDir := filepath.Join(p.root, filepath.FromSlash(p.project))
	var out []projectRuleSpec
	for _, name := range fe.Rules.ProjectNames() {
		pr := fe.ProjectRules[name]
		abs := filepath.Join(projectDir, filepath.FromSlash(pr.Module))
		if _, err := os.Stat(abs); err != nil {
			return nil, errors.Errorf("web: project rule %s: no module %s in %s", name, pr.Module, projectDir)
		}
		files := make([]string, len(pr.Files))
		for i, g := range pr.Files {
			files[i] = path.Join(p.project, g)
		}
		out = append(out, projectRuleSpec{Name: name, Module: abs, Options: pr.Options, Files: files})
	}
	return out, nil
}

// placed makes a file-size finding about the whole file, and drops it for a
// component, which componentsize sizes.
func placed(f *File, fd model.Finding) (model.Finding, bool) {
	if fd.Rule != model.RuleFileSize {
		return fd, true
	}
	if strings.HasSuffix(f.Rel, ".vue") {
		return fd, false
	}
	fd.Line, fd.EndLine, fd.Func = 1, 0, ""
	return fd, true
}

// noiseFindings are the file's banners, end-of-block and change-log
// comments, judged as in every language.
func noiseFindings(f *File, lf lintFile) []model.Finding {
	var out []model.Finding
	for _, c := range lf.Comments {
		if why := base.NoiseComment(c.Text, c.Code); why != "" {
			out = append(out, model.Finding{Rule: model.RuleNoiseComment, File: f.Rel, Package: f.Dir,
				Func: innermost(lf.Funcs, c.Line), Line: c.Line, Value: 1, Message: why})
		}
	}
	return out
}

// innermost names the innermost function span holding line, or "".
func innermost(spans []span, line int) string {
	best := -1
	for i, s := range spans {
		if s.Line <= line && line <= s.EndLine && (best < 0 || s.Line >= spans[best].Line) {
			best = i
		}
	}
	if best < 0 {
		return ""
	}
	return spans[best].Name
}

func newFinding(f *File, r lintResult) model.Finding {
	return model.Finding{
		Rule: r.Rule, File: f.Rel, Package: f.Dir, Func: r.Func,
		Line: r.Line, EndLine: r.EndLine, Value: r.Value, Limit: r.Limit, Message: message(r), KeyDetail: r.KeyDetail,
	}
}

func message(r lintResult) string {
	if format, ok := messages[r.Rule]; ok {
		return fmt.Sprintf(format, r.Value, r.Limit)
	}
	if m, ok := metricMessages[r.Rule]; ok {
		return m(r.Value, r.Limit)
	}
	if m := eslintMagic.FindStringSubmatch(r.Message); r.Rule == model.RuleMnd && m != nil {
		return base.MagicNumberMessage(m[1], "expression")
	}
	if r.Rule == model.RuleFunlen {
		unit := "statements"
		if strings.Contains(r.Message, "lines") {
			unit = "lines"
		}
		return fmt.Sprintf("%d %s (> %d)", r.Value, unit, r.Limit)
	}
	return r.Message
}

// foldAPIStyle reports a component written with the Options API once, not
// once per option.
func foldAPIStyle(fs []model.Finding) []model.Finding {
	if len(fs) == 0 {
		return nil
	}
	fd := fs[0]
	fd.Func, fd.Value, fd.EndLine = "", len(fs), fs[len(fs)-1].Line
	fd.Message = fmt.Sprintf("Options API (%d places): convert to <script setup lang=\"ts\">", len(fs))
	return []model.Finding{fd}
}
