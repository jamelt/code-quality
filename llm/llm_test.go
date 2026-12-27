package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"text/template"
	"time"

	"codequality/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunTurnsAnswersIntoFindingsAndCaches(t *testing.T) {
	reply := "Sure:\n" + `{"findings":[{"rule":"llm-comments","line":12,"endLine":13,"message":" restates the code "},` +
		`{"rule":"made-up","line":99,"message":"x"}]}`
	srv, calls := fakeServer(t, 0, reply)
	r := newTestRunner(t, srv.URL, 10)

	adv, err := r.Run(context.Background(), []Check{check(cand("A"))})
	fs, notes := adv.Findings, adv.Notes
	require.NoError(t, err)
	require.Len(t, fs, 2)
	assert.Equal(t, model.Finding{Rule: "llm-comments", File: "p/a.go", Package: "p", Func: "A", Line: 12, EndLine: 13, Value: 1, Message: "restates the code"}, fs[0])
	assert.Equal(t, "llm-naming", fs[1].Rule, "unknown rules fall back to the check's first")
	assert.Equal(t, 20, fs[1].Line, "lines are kept inside the candidate")
	assert.Equal(t, []string{"llm: 1 calls to qwen, 0 answers from cache, 0 unreadable"}, notes)

	again := newTestRunner(t, srv.URL, 10)
	again.cache = r.cache
	adv, err = again.Run(context.Background(), []Check{check(cand("A"))})
	fs, notes = adv.Findings, adv.Notes
	require.NoError(t, err)
	assert.Len(t, fs, 2)
	assert.Equal(t, int32(1), calls.Load(), "the second run is served from the cache")
	assert.Contains(t, notes[0], "1 answers from cache")
}

func newTestRunner(t *testing.T, url string, maxCalls int) *Runner {
	t.Helper()
	cache, err := NewCache(t.TempDir())
	require.NoError(t, err)
	return NewRunner(NewClient(Endpoint{URL: url + "/v1/", Model: "qwen"}, 5*time.Second), cache, maxCalls)
}

func cand(fn string) Candidate {
	return Candidate{File: "p/a.go", Package: "p", Func: fn, Line: 10, EndLine: 20, Code: "   10  func " + fn + "() {}"}
}

func check(cands ...Candidate) Check {
	return Check{
		Name: "review", Version: "1", Rules: []string{"llm-naming", "llm-comments"},
		System: "sys", Prompt: template.Must(template.New("p").Parse("Look at {{.Func}}:\n{{.Code}}")),
		Candidates: cands,
	}
}

// fakeServer answers chat completions with reply, or with status when set.
func fakeServer(t *testing.T, status int, reply string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, "/v1/chat/completions", r.URL.Path)
		var req chatRequest
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, "qwen", req.Model)
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": reply}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestRunStopsWhenTheServerIsBusy(t *testing.T) {
	srv, calls := fakeServer(t, http.StatusServiceUnavailable, "")
	r := newTestRunner(t, srv.URL, 10)
	adv, err := r.Run(context.Background(), []Check{check(cand("A"), cand("B"), cand("C"))})
	fs, notes := adv.Findings, adv.Notes
	require.NoError(t, err, "an unavailable server never fails the run")
	assert.Empty(t, fs)
	assert.Equal(t, int32(1), calls.Load(), "no more calls after the first refusal")
	require.Len(t, notes, 2)
	assert.Contains(t, notes[1], "stopped early: status 503: model server unavailable")
}

func TestRunStopsWhenTheServerIsGone(t *testing.T) {
	srv, _ := fakeServer(t, 0, "{}")
	url := srv.URL
	srv.Close()
	adv, err := newTestRunner(t, url, 10).Run(context.Background(), []Check{check(cand("A"))})
	notes := adv.Notes
	require.NoError(t, err)
	assert.Contains(t, notes[1], "model server unavailable")
}

func TestRunKeepsToTheBudget(t *testing.T) {
	srv, calls := fakeServer(t, 0, `{"findings":[]}`)
	adv, err := newTestRunner(t, srv.URL, 2).Run(context.Background(), []Check{check(cand("A"), cand("B"), cand("C"))})
	notes := adv.Notes
	require.NoError(t, err)
	assert.Equal(t, int32(2), calls.Load())
	assert.Contains(t, notes[1], "the budget of 2 calls is spent")
}

func TestRunSkipsUnreadableAnswers(t *testing.T) {
	srv, calls := fakeServer(t, 0, "I think the names are fine.")
	adv, err := newTestRunner(t, srv.URL, 10).Run(context.Background(), []Check{check(cand("A"), cand("B"))})
	fs, notes := adv.Findings, adv.Notes
	require.NoError(t, err)
	assert.Empty(t, fs)
	assert.Equal(t, int32(2), calls.Load(), "a bad answer does not stop the run")
	assert.Equal(t, []string{"llm: 2 calls to qwen, 0 answers from cache, 2 unreadable"}, notes)
}

func TestKeyChangesWithEveryPart(t *testing.T) {
	assert.Equal(t, Key("a", "b"), Key("a", "b"))
	assert.NotEqual(t, Key("a", "b"), Key("ab", ""))
	assert.NotEqual(t, Key("a", "b"), Key("a", "c"))
}

func TestClientSendsTheKeyAsBearer(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "{}"}}},
		})
	}))
	t.Cleanup(srv.Close)
	c := NewClient(Endpoint{URL: srv.URL + "/v1", Model: "m", APIKey: "k123"}, 5*time.Second)
	_, err := c.Complete(context.Background(), "s", "u")
	require.NoError(t, err)
	assert.Equal(t, "Bearer k123", auth)
}
