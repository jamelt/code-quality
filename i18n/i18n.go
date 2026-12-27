// Package i18n checks the message catalogues: a message-ID
// convention for a catalogue, a flat "id: text" YAML map.
// It returns the same model.Result as the Go and web checks, so reports, the
// ratchet and the debt score work unchanged.
package i18n

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pkg/errors"
	"gopkg.in/yaml.v3"

	"codequality/config"
	"codequality/gitdiff"
	"codequality/model"
	"codequality/ratchet"
	"codequality/score"
)

// nonIDChars are the runs of characters that become one underscore in a
// message ID.
var nonIDChars = regexp.MustCompile(`[^a-z0-9]+`)

// Options says what to check and against what.
type Options struct {
	Root     string // findings are relative to this directory
	DiffRef  string // ratchet against the merge base of this git ref
	Baseline string // ratchet against this baseline file
	// Notes start the result's notes, such as why a check was skipped.
	Notes []string
}

// entry is one line of the catalogue.
type entry struct {
	id   string
	text string
	line int
}

// catalog is a parsed catalogue, indexed for the rule's two checks.
type catalog struct {
	entries []entry
	byID    map[string]entry
	byText  map[string][]entry
}

// Run checks the catalogue named in the config with cfg.
func Run(cfg *config.Config, opts Options) (*model.Result, error) {
	start := time.Now()
	res := &model.Result{
		Root: opts.Root, Rules: model.I18nRules,
		ReportOnly: reportOnly(&cfg.I18N.Rules), Notes: opts.Notes,
	}
	rel := cfg.I18N.Catalog
	if rel == "" {
		res.Notes = append(res.Notes, "i18n: no catalogue configured (set i18n.catalog)")
		res.Elapsed = time.Since(start)
		return res, nil
	}
	data, err := os.ReadFile(filepath.Join(opts.Root, filepath.FromSlash(rel)))
	if err != nil {
		if os.IsNotExist(err) {
			res.Notes = append(res.Notes, "i18n: no catalogue at "+rel+" in this tree")
			res.Elapsed = time.Since(start)
			return res, nil
		}
		return nil, errors.Wrap(err, "read the catalogue")
	}
	headCat, err := parseCatalog(string(data))
	if err != nil {
		return nil, err
	}
	res.Files, res.Lines = 1, countLines(data)
	rule := &cfg.I18N.Rules.MsgID
	base, err := baseCatalog(opts, rel)
	if err != nil {
		return nil, err
	}
	msgID := msgIDRule{rel: rel, words: rule.PhraseWords, keep: rule.KeepPrefixes}
	if rule.Enabled {
		res.Findings = msgID.judge(headCat, base.cat)
	}
	if err := msgID.applyRatchet(opts, base, res); err != nil {
		return nil, err
	}
	grades := cfg.Score.Grades
	score.Scale{Rules: &cfg.I18N.Rules, Grades: grades}.Fill(res, map[string]int{path.Dir(rel): res.Lines})
	res.Elapsed = time.Since(start)
	return res, nil
}

// ratchetBase is what the ratchet compares against: the catalogue at the
// merge base and the diff to it (nil outside --diff mode).
type ratchetBase struct {
	cat  *catalog
	diff *gitdiff.Diff
}

// baseCatalog is the catalogue the ratchet compares against: the one at the
// merge base in --diff mode, absent otherwise, in which case the full report
// judges every entry.
func baseCatalog(opts Options, rel string) (ratchetBase, error) {
	if opts.DiffRef == "" {
		return ratchetBase{cat: &catalog{byID: map[string]entry{}}}, nil
	}
	d, err := gitdiff.Open(opts.Root, opts.DiffRef, rel)
	if err != nil {
		return ratchetBase{}, err
	}
	if !d.BaseExists(rel) {
		return ratchetBase{cat: &catalog{byID: map[string]entry{}}, diff: d}, nil // the catalogue is new in this branch
	}
	data, err := d.BaseContent(rel)
	if err != nil {
		return ratchetBase{}, err
	}
	cat, err := parseCatalog(string(data))
	if err != nil {
		return ratchetBase{}, errors.Wrap(err, "the catalogue at the merge base")
	}
	return ratchetBase{cat: cat, diff: d}, nil
}

// msgIDRule is the message-ID rule for the catalogue at rel: short phrases
// have at most words words.
type msgIDRule struct {
	rel   string
	words int
	keep  []string // KeepPrefixes
}

// kept says whether an ID has a keep prefix: reserved for the code that
// builds the key at runtime, so it is never deleted, renamed or reused
// elsewhere, and other IDs may share its text.
func (r msgIDRule) kept(id string) bool {
	for _, p := range r.keep {
		if p != "" && strings.HasPrefix(id, p) {
			return true
		}
	}
	return false
}

// applyRatchet fills res.New and res.Ratchet; in --diff mode the base is the
// catalogue at the merge base, so only findings for IDs the branch adds fail,
// and older debt never blocks.
func (r msgIDRule) applyRatchet(opts Options, b ratchetBase, res *model.Result) error {
	switch {
	case b.diff != nil:
		base := r.judge(b.cat, b.cat)
		res.New = ratchet.Worse(res.Findings, ratchet.Groups(base), nil)
		res.Ratchet = "changes since " + opts.DiffRef + " (merge base " + b.diff.Base[:min(10, len(b.diff.Base))] + ")"
	case opts.Baseline != "":
		groups, err := ratchet.Load(opts.Baseline)
		if err != nil {
			return err
		}
		res.New = ratchet.Worse(res.Findings, groups, nil)
		res.Ratchet = "baseline " + opts.Baseline
	}
	return nil
}

// judge applies the rule to every entry of the catalogue.
func (r msgIDRule) judge(c, base *catalog) []model.Finding {
	var out []model.Finding
	for _, e := range c.entries {
		if r.kept(e.id) {
			continue // looked up at runtime: never deleted or renamed
		}
		var msg string
		if other, ok := c.reusable(e, base, r.kept); ok {
			msg = fmt.Sprintf("%s repeats the text of %s; reuse %s and delete %s", e.id, other, other, e.id)
		} else if want, ok := phraseID(e.text, r.words); ok && want != e.id {
			msg = fmt.Sprintf("short phrase %q: its ID must be %s (the phrase in snake_case), not %s", e.text, want, e.id)
		}
		if msg != "" {
			out = append(out, model.Finding{
				Rule: model.RuleMsgID, File: r.rel, Package: path.Dir(r.rel),
				Func: e.id, Line: e.line, Message: msg,
			})
		}
	}
	return out
}

// catalog

// reusable returns the ID of an entry with the same text that e should
// reuse. An entry the base already had is judged by position only, against
// other old entries, so the legacy debt is listed the same in the full
// report and in the ratchet, and the branch's additions never change it.
// An entry the branch adds is judged against every duplicate, position
// independent, as in the Go ratchet.
func (c *catalog) reusable(e entry, base *catalog, kept func(string) bool) (string, bool) {
	for _, other := range c.byText[normalizeText(e.text)] {
		if other.id == e.id {
			continue
		}
		if kept(other.id) {
			continue // reserved for the code that builds the key: never offered for reuse
		}
		if inBase(base, e.id) {
			if inBase(base, other.id) && other.line < e.line {
				return other.id, true
			}
		} else if other.line < e.line || inBase(base, other.id) {
			return other.id, true
		}
	}
	return "", false
}

func inBase(c *catalog, id string) bool {
	_, ok := c.byID[id]
	return ok
}

// normalizeText is the text comparison: trimmed, whitespace collapsed and
// case-insensitive.
func normalizeText(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

// parseCatalog parses a flat "id: text" map, keeping entry order and lines.
func parseCatalog(data string) (*catalog, error) {
	c := &catalog{byID: map[string]entry{}, byText: map[string][]entry{}}
	if strings.TrimSpace(data) == "" {
		return c, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(data), &doc); err != nil {
		return nil, errors.Wrap(err, "parse the message catalogue")
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("the message catalogue is not a flat id: text map")
	}
	m := doc.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, val := m.Content[i], m.Content[i+1]
		if val.Kind != yaml.ScalarNode {
			continue
		}
		e := entry{id: key.Value, text: val.Value, line: key.Line}
		c.entries = append(c.entries, e)
		c.byID[e.id] = e
		norm := normalizeText(e.text)
		c.byText[norm] = append(c.byText[norm], e)
	}
	return c, nil
}

// phraseID is the ID a short phrase must have, and false for anything that is
// not a short phrase: sentences, plurals, placeholders, markup, numbers.
func phraseID(text string, words int) (string, bool) {
	t := strings.TrimSpace(text)
	if n := len(strings.Fields(t)); n == 0 || n > words ||
		strings.ContainsAny(t, "{}%|<>") || strings.ContainsAny(t[len(t)-1:], ".!?") {
		return "", false
	}
	t = strings.NewReplacer("'", "", "’", "").Replace(strings.ToLower(t))
	id := strings.Trim(nonIDChars.ReplaceAllString(t, "_"), "_")
	return id, id != "" && strings.ContainsAny(id, "abcdefghijklmnopqrstuvwxyz")
}

// reportOnly names the rules whose findings never fail a run.
func reportOnly(rules *config.I18NRules) map[string]bool {
	out := map[string]bool{}
	for _, r := range model.I18nRules {
		if !rules.Gates(r.Name) {
			out[r.Name] = true
		}
	}
	return out
}

func countLines(data []byte) int {
	return strings.Count(string(data), "\n")
}
