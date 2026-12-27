// Package llm is the slow path: it asks a language model about code that
// metrics cannot judge (reuse, naming, whether a comment helps, how to split
// a function). It is opt-in, sends one request at a time, caches answers by
// content, and its findings are advisory: they never fail a run.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/pkg/errors"
)

// ErrUnavailable means the model server is busy or unreachable; the run
// skips its remaining calls instead of failing.
var ErrUnavailable = errors.New("model server unavailable")

// Endpoint is an OpenAI-compatible chat completions server.
type Endpoint struct {
	URL    string // base URL, usually ending in /v1
	Model  string
	APIKey string // sent as a bearer token when set; never logged
}

// Client asks an OpenAI-compatible endpoint. The slow path makes one call at
// a time, never retries (a failure stops the run), and always asks for a
// JSON object.
type Client struct {
	ep   Endpoint
	http *http.Client
}

// NewClient returns a client for the endpoint; timeout bounds each call.
func NewClient(ep Endpoint, timeout time.Duration) *Client {
	return &Client{ep: ep, http: &http.Client{Timeout: timeout}}
}

// Client

// Model names the model the client asks, for cache keys.
func (c *Client) Model() string {
	return c.ep.Model
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model          string            `json:"model"`
	Messages       []chatMessage     `json:"messages"`
	ResponseFormat map[string]string `json:"response_format"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

// Complete sends one system and user message and returns the reply text.
func (c *Client) Complete(ctx context.Context, system, user string) (string, error) {
	body, err := json.Marshal(chatRequest{
		Model:          c.ep.Model,
		Messages:       []chatMessage{{Role: "system", Content: system}, {Role: "user", Content: user}},
		ResponseFormat: map[string]string{"type": "json_object"},
	})
	if err != nil {
		return "", errors.Wrap(err, "encode chat request")
	}
	url := strings.TrimSuffix(c.ep.URL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", errors.Wrap(err, "chat request")
	}
	req.Header.Set("Content-Type", "application/json")
	if c.ep.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.ep.APIKey)
	}
	return c.send(req)
}

// send posts the request and reads the first choice. A busy server (503,
// 429) or a dropped connection is ErrUnavailable and stops the run; a
// rejected request is reported with its status.
func (c *Client) send(req *http.Request) (string, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return "", errors.Wrap(ErrUnavailable, err.Error())
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", errors.Wrap(ErrUnavailable, err.Error())
	}
	switch {
	case resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusTooManyRequests:
		return "", errors.Wrapf(ErrUnavailable, "status %d", resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return "", errors.Errorf("model server status %d: %.200s", resp.StatusCode, data)
	}
	var out chatResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return "", errors.Wrap(err, "read chat response")
	}
	if len(out.Choices) == 0 {
		return "", errors.New("model server returned no choices")
	}
	return out.Choices[0].Message.Content, nil
}
