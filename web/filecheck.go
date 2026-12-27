package web

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"codequality/config"
	"codequality/model"
)

// kebab is a kebab-case file name with dotted suffixes (user-card.vue,
// use-cart.ts, user-card.spec.ts, vite.config.ts).
var kebab = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*(\.[a-z0-9]+(-[a-z0-9]+)*)*$`)

// testStem matches a test file's stem: use-x.test, x-store.spec, use-x.dom.test.
var testStem = regexp.MustCompile(`\.(test|spec)$`)

// sizeFindings flags components over the size guideline.
func sizeFindings(files []*File, r *config.Rule) []model.Finding {
	var out []model.Finding
	for _, f := range files {
		if !f.IsVue() || !f.checkedBy(r) {
			continue
		}
		if n := f.LineCount(); n > r.Lines {
			msg := fmt.Sprintf("component has %d lines (> %d): split it by responsibility", n, r.Lines)
			out = append(out, f.finding(model.Finding{Rule: model.RuleComponentSize, Line: 1, Value: n, Limit: r.Lines, Message: msg}))
		}
	}
	return out
}

// nameFindings checks file names against the convention: kebab-case, and a name
// that matches the file's role (use-x.ts exports useX, x-store.ts defines a
// store). Roles need what the runner saw in each file.
func nameFindings(files []*File, facts map[string]lintFile, r *config.Rule) []model.Finding {
	var out []model.Finding
	for _, f := range files {
		if !f.checkedBy(r) {
			continue
		}
		if msg := nameProblem(f.Rel, facts[f.Abs]); msg != "" {
			out = append(out, f.finding(model.Finding{Rule: model.RuleFilename, Line: 1, Value: 1, Message: msg}))
		}
	}
	return out
}

func nameProblem(rel string, facts lintFile) string {
	base := path.Base(rel)
	stem := strings.TrimSuffix(base, path.Ext(base))
	// A test file (use-x.test.ts, x-store.spec.ts, use-x.dom.test.ts) names
	// the module it tests, not a role of its own: it exports no composable and
	// defines no store, so only the kebab-case check applies to it.
	test := testStem.MatchString(stem)
	switch {
	case !kebab.MatchString(stem):
		return fmt.Sprintf("%s is not kebab-case", base)
	case test:
		return ""
	case strings.HasPrefix(stem, "use-") && path.Ext(base) == ".ts" && !slices.Contains(facts.Exports, composableName(stem)):
		return fmt.Sprintf("%s should export %s", base, composableName(stem))
	case strings.HasSuffix(stem, "-store") && path.Ext(base) == ".ts" && !facts.Stores:
		return fmt.Sprintf("%s does not define a store (defineStore)", base)
	}
	return ""
}

// composableName is the export a composable file is named for:
// use-cart-items -> useCartItems.
func composableName(stem string) string {
	parts := strings.Split(stem, "-")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}
