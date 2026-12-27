package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/pkg/errors"
)

// answerStart finds where the JSON answer begins in opencode's output, which
// may also show tool calls and other text.
var answerStart = regexp.MustCompile(`\{\s*"findings"\s*:`)

// Opencode asks through the opencode CLI instead of a model server, so the
// user's own opencode setup (server, model, credentials) does the talking.
// It runs the read-only plan agent and archives the sessions it creates.
type Opencode struct {
	bin     string // path to the opencode binary
	model   string // provider/model#variant, or "" for opencode's default
	agent   string
	dir     string // working directory: the repository
	timeout time.Duration
}

// OpencodeConfig says how to run opencode: the binary, the model ("" for
// opencode's default), the agent, the working directory and the per-call
// timeout.
type OpencodeConfig struct {
	Bin, Model, Agent, Dir string
	Timeout                time.Duration
}

// NewOpencode runs opencode as cfg says.
func NewOpencode(cfg OpencodeConfig) *Opencode {
	return &Opencode{bin: cfg.Bin, model: cfg.Model, agent: cfg.Agent, dir: cfg.Dir, timeout: cfg.Timeout}
}

// Opencode

// Model names the backend and model, for cache keys and notes.
func (o *Opencode) Model() string {
	if o.model == "" {
		return "opencode (default model)"
	}
	return "opencode " + o.model
}

// Complete sends one message and returns the answer's JSON object.
func (o *Opencode) Complete(ctx context.Context, system, user string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, o.bin, o.args(system, user)...)
	cmd.Dir = o.dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", errors.Wrapf(ErrUnavailable, "opencode: %v: %.200s", err, strings.TrimSpace(stderr.String()))
	}
	return lastAnswer(string(out)), nil
}

func (o *Opencode) args(system, user string) []string {
	args := []string{"run", "--agent", o.agent, "--archived", "--title", "codequality review"}
	if o.model != "" {
		args = append(args, "--model", o.model)
	}
	msg := system + "\n\n" + user + "\n\nDo not use any tools and do not change any files: answer only from the code above."
	return append(args, msg)
}

// lastAnswer returns the last {"findings": ...} object in out, or out itself
// when there is none, so the runner reports it as unreadable.
func lastAnswer(out string) string {
	locs := answerStart.FindAllStringIndex(out, -1)
	if len(locs) == 0 {
		return out
	}
	var v json.RawMessage
	if err := json.NewDecoder(strings.NewReader(out[locs[len(locs)-1][0]:])).Decode(&v); err != nil {
		return out
	}
	return string(v)
}
