package rules

import (
	"go/ast"
	"sort"
	"strings"

	"codequality/base"

	"codequality/config"
	"codequality/llm"
	"codequality/source"
)

// maxHelpers caps the shared helpers offered per question: the model servers
// are slow on long prompts, so retrieval keeps only the likeliest matches.
const maxHelpers = 25

// commonWords match nearly everything, so they never link code to a helper.
var commonWords = base.ToSet(`func return string error err nil int bool byte var const type struct interface
map range for else case switch default package import true false len make append new ctx context the and`)

// helper is one exported function of the shared code.
type helper struct {
	line  string // "dir.Name(params) results — first doc sentence"
	words map[string]bool
}

// index holds the shared code's exported functions for the reuse check.
type index struct {
	helpers []helper
}

func newIndex(files []*source.File, cfg *config.LLM) *index {
	idx := &index{}
	for _, f := range files {
		if f.IsTest || !cfg.Indexed(f.Rel) {
			continue
		}
		for _, d := range f.AST.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && ast.IsExported(fn.Name.Name) {
				idx.helpers = append(idx.helpers, describe(f, fn))
			}
		}
	}
	return idx
}

func describe(f *source.File, fn *ast.FuncDecl) helper {
	sig := string(f.Src[f.Fset.Position(fn.Type.Params.Pos()).Offset:f.Fset.Position(fn.Type.End()).Offset])
	line := f.Dir + "." + fn.Name.Name + sig
	if fn.Doc != nil {
		doc := fn.Doc.Text()
		if i := strings.IndexAny(doc, ".\n"); i > 0 {
			doc = doc[:i]
		}
		line += " — " + strings.TrimSpace(doc)
	}
	return helper{line: line, words: wordSet(fn.Name.Name + " " + line)}
}

// index

// withContext keeps candidates outside the shared code that share words with
// some helpers, and gives them those helpers, best match first.
func (idx *index) withContext(cfg *config.LLM) func(llm.Candidate) (llm.Candidate, bool) {
	return func(c llm.Candidate) (llm.Candidate, bool) {
		if cfg.Indexed(c.File) {
			return c, false
		}
		matches := idx.match(wordSet(c.Func + " " + c.Code))
		if len(matches) == 0 {
			return c, false // nothing to compare with: save the call
		}
		c.Context = strings.Join(matches, "\n")
		return c, true
	}
}

func (idx *index) match(words map[string]bool) []string {
	type scored struct {
		line  string
		score int
	}
	var hits []scored
	for _, h := range idx.helpers {
		n := 0
		for w := range h.words {
			if words[w] {
				n++
			}
		}
		if n >= 2 {
			hits = append(hits, scored{h.line, n})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := make([]string, 0, min(len(hits), maxHelpers))
	for i := 0; i < len(hits) && i < maxHelpers; i++ {
		out = append(out, hits[i].line)
	}
	return out
}

// wordSet splits identifiers and prose into lowercase words of 3+ letters,
// dropping Go keywords and very common names that match everything.
func wordSet(text string) map[string]bool {
	out := map[string]bool{}
	for _, tok := range strings.FieldsFunc(text, base.NotLetter) {
		for _, w := range base.SplitName(tok) {
			if len(w) >= 3 && !commonWords[w] && strings.Trim(w, "0123456789") != "" {
				out[stem(w)] = true
			}
		}
	}
	return out
}

// stem drops common English endings so "quoted", "quotes" and "quote" meet.
func stem(w string) string {
	for _, suffix := range []string{"ing", "ed", "es", "e", "s"} {
		if len(w) > len(suffix)+2 && strings.HasSuffix(w, suffix) {
			return strings.TrimSuffix(w, suffix)
		}
	}
	return w
}
