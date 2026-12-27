package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"text/template"

	"github.com/pkg/errors"

	"codequality/model"
)

// answerFormat is appended to every prompt so all checks answer alike.
const answerFormat = `
Answer with JSON only, in this shape:
{"findings": [{"rule": "<one of: %s>", "line": <first line>, "endLine": <last line>, "func": "<name>", "message": "<one or two sentences: what and why, and the fix>"}]}
Use the line numbers shown in the code. Report only what a careful senior reviewer would raise; return {"findings": []} when nothing is worth saying.`

// errBadAnswer marks a reply that is not the JSON asked for: that candidate
// gets no answer, and the run carries on.
var errBadAnswer = errors.New("unreadable model answer")

// Check is one question a language asks the model, about each candidate.
type Check struct {
	Name    string
	Version string   // part of the cache key: bump it when the prompt changes
	Rules   []string // rule names an answer may use; the first is the default
	System  string
	Prompt  *template.Template // executed with a Candidate
	// Candidates are the code to ask about, chosen by the fast path.
	Candidates []Candidate
}

// Candidate is one piece of code to ask about.
type Candidate struct {
	File, Package, Func string
	Line, EndLine       int
	Code                string // numbered source lines
	Context             string // check-specific: an index of reusable code, say
}

// Item is one point the model raised.
type Item struct {
	Rule    string `json:"rule"`
	Line    int    `json:"line"`
	EndLine int    `json:"endLine"`
	Func    string `json:"func"`
	Message string `json:"message"`
}

// Completer is the model; *Client is one.
type Completer interface {
	Complete(ctx context.Context, system, user string) (string, error)
	Model() string
}

// Runner asks checks one call at a time, within a budget.
type Runner struct {
	model    Completer
	cache    *Cache
	maxCalls int
	calls    int
	bad      int    // unreadable answers
	stopped  string // why the runner stopped asking, once it has
}

// NewRunner asks m, caching in c, making at most maxCalls uncached calls.
func NewRunner(m Completer, c *Cache, maxCalls int) *Runner {
	return &Runner{model: m, cache: c, maxCalls: maxCalls}
}

// Runner

// Advice is what a run of the slow path found, with notes for the report:
// calls made, answers from cache, and why it stopped early, if it did.
type Advice struct {
	Findings []model.Finding
	Notes    []string
}

// answer is one candidate's items and whether they came from the cache.
type answer struct {
	items  []Item
	cached bool
}

// Run asks every check about its candidates. Only a malformed check is an
// error.
func (r *Runner) Run(ctx context.Context, checks []Check) (Advice, error) {
	var out []model.Finding
	cached := 0
	for _, ch := range checks {
		for _, cand := range ch.Candidates {
			a, err := r.ask(ctx, ch, cand)
			if err != nil {
				return Advice{}, err
			}
			if a.cached {
				cached++
			}
			out = append(out, findings(ch, cand, a.items)...)
		}
	}
	return Advice{Findings: out, Notes: r.notes(cached)}, nil
}

func (r *Runner) notes(cached int) []string {
	notes := []string{fmt.Sprintf("llm: %d calls to %s, %d answers from cache, %d unreadable", r.calls, r.model.Model(), cached, r.bad)}
	if r.stopped != "" {
		notes = append(notes, "llm: stopped early: "+r.stopped)
	}
	return notes
}

// ask answers one candidate from the cache or the model; once the runner has
// stopped, uncached candidates get no answer.
func (r *Runner) ask(ctx context.Context, ch Check, cand Candidate) (answer, error) {
	prompt, err := render(ch, cand)
	if err != nil {
		return answer{}, err
	}
	key := Key(ch.Name, ch.Version, r.model.Model(), ch.System, prompt)
	if items, ok := r.cache.Get(key); ok {
		return answer{items: items, cached: true}, nil
	}
	if r.stopped != "" {
		return answer{}, nil
	}
	if r.calls >= r.maxCalls {
		r.stopped = fmt.Sprintf("the budget of %d calls is spent", r.maxCalls)
		return answer{}, nil
	}
	r.calls++
	items, err := r.complete(ctx, ch, prompt)
	switch {
	case errors.Is(err, errBadAnswer):
		r.bad++
		return answer{}, nil
	case err != nil:
		r.stopped = err.Error() // unavailable or misconfigured: later calls would fail too
		return answer{}, nil
	}
	r.cache.Put(key, items)
	return answer{items: items}, nil
}

func (r *Runner) complete(ctx context.Context, ch Check, prompt string) ([]Item, error) {
	reply, err := r.model.Complete(ctx, ch.System, prompt)
	if err != nil {
		return nil, err
	}
	return parseItems(reply)
}

func render(ch Check, cand Candidate) (string, error) {
	var b bytes.Buffer
	if err := ch.Prompt.Execute(&b, cand); err != nil {
		return "", errors.Wrapf(err, "render %s prompt", ch.Name)
	}
	fmt.Fprintf(&b, answerFormat, strings.Join(ch.Rules, ", "))
	return b.String(), nil
}

// parseItems reads the JSON answer, tolerating text around the object.
func parseItems(reply string) ([]Item, error) {
	start, end := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if start < 0 || end < start {
		return nil, errors.Wrapf(errBadAnswer, "not JSON: %.120s", reply)
	}
	var ans struct {
		Findings []Item `json:"findings"`
	}
	if err := json.Unmarshal([]byte(reply[start:end+1]), &ans); err != nil {
		return nil, errors.Wrapf(errBadAnswer, "%v: %.120s", err, reply)
	}
	return ans.Findings, nil
}

// findings turns items into report-only findings, keeping them inside the
// candidate and on the check's rules.
func findings(ch Check, cand Candidate, items []Item) []model.Finding {
	allowed := map[string]bool{}
	for _, r := range ch.Rules {
		allowed[r] = true
	}
	var out []model.Finding
	for _, it := range items {
		if !allowed[it.Rule] {
			it.Rule = ch.Rules[0]
		}
		line := clamp(it.Line, cand.Line, cand.EndLine)
		out = append(out, model.Finding{
			Rule: it.Rule, File: cand.File, Package: cand.Package, Func: cand.Func,
			Line: line, EndLine: clamp(max(it.EndLine, line), line, cand.EndLine),
			Value: 1, Message: strings.TrimSpace(it.Message),
		})
	}
	return out
}

func clamp(v, lo, hi int) int {
	return min(max(v, lo), hi)
}
