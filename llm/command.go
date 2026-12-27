package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/errors"
)

// Command is the plug-in provider: any program that reads one question as
// JSON on stdin, {"system": "...", "user": "..."}, and prints the answer's
// JSON object ({"findings": [...]}) on stdout. Other text around the
// object is ignored, as with opencode. A non-zero exit is ErrUnavailable.
type Command struct {
	argv    []string
	dir     string
	timeout time.Duration
}

// NewCommand runs argv in dir with the per-call timeout.
func NewCommand(argv []string, dir string, timeout time.Duration) *Command {
	return &Command{argv: argv, dir: dir, timeout: timeout}
}

// Command

// Model names the program, for cache keys and notes.
func (c *Command) Model() string {
	return strings.TrimSpace("command " + filepath.Base(c.argv[0]) + " " + strings.Join(c.argv[1:], " "))
}

// Complete sends one question and returns the answer's JSON object.
func (c *Command) Complete(ctx context.Context, system, user string) (string, error) {
	in, err := json.Marshal(map[string]string{"system": system, "user": user})
	if err != nil {
		return "", errors.Wrap(err, "encode question")
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.argv[0], c.argv[1:]...)
	cmd.Dir = c.dir
	cmd.Stdin = bytes.NewReader(in)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", errors.Wrapf(ErrUnavailable, "%s: %v: %.200s", filepath.Base(c.argv[0]), err, strings.TrimSpace(stderr.String()))
	}
	return lastAnswer(string(out)), nil
}
