package shell

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/pkg/errors"

	"codequality/config"
	"codequality/model"
)

// shellcheckBatch bounds the files per shellcheck run, to stay well under
// the argument-length limit.
const shellcheckBatch = 200

// ErrNoShellcheck says the shellcheck binary is missing. It is an error,
// not a skip: a run that silently drops the bug checks would pass code it
// never checked.
var ErrNoShellcheck = errors.New("shellcheck is not installed or not on PATH: " +
	"install it (brew install shellcheck, apt install shellcheck) " +
	"or set shell.rules.shellcheck.enabled: false")

// scComment is one finding in shellcheck's json1 output.
type scComment struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	EndLine int    `json:"endLine"`
	Level   string `json:"level"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// shellcheck runs the shellcheck binary on the scripts it applies to.
func shellcheck(root string, cfg config.ShellCheck, scripts []*Script) ([]model.Finding, error) {
	if len(scripts) == 0 {
		return nil, nil
	}
	bin, err := exec.LookPath("shellcheck")
	if err != nil {
		return nil, ErrNoShellcheck
	}
	byRel := make(map[string]*Script, len(scripts))
	for _, s := range scripts {
		byRel[s.Rel] = s
	}
	run := shellcheckRun{bin: bin, root: root, cfg: cfg}
	var out []model.Finding
	for batch := range slices.Chunk(scripts, shellcheckBatch) {
		comments, err := run.batch(batch)
		if err != nil {
			return nil, err
		}
		for _, c := range comments {
			if s := byRel[c.File]; s != nil {
				out = append(out, scFinding(s, c))
			}
		}
	}
	return out, nil
}

// shellcheckRun is how to run shellcheck: the binary, the directory the
// script paths are relative to, and the settings.
type shellcheckRun struct {
	bin, root string
	cfg       config.ShellCheck
}

// batch runs shellcheck once on scripts.
func (r shellcheckRun) batch(scripts []*Script) ([]scComment, error) {
	args := []string{"--format=json1", "--norc", "--external-sources", "--source-path=SCRIPTDIR",
		"--severity=" + r.cfg.Severity}
	if len(r.cfg.Enable) > 0 {
		args = append(args, "--enable="+strings.Join(r.cfg.Enable, ","))
	}
	if len(r.cfg.Disable) > 0 {
		args = append(args, "--exclude="+strings.Join(r.cfg.Disable, ","))
	}
	for _, s := range scripts {
		args = append(args, s.Rel)
	}
	cmd := exec.Command(r.bin, args...)
	cmd.Dir = r.root
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return nil, errors.Wrapf(err, "shellcheck: %s", strings.TrimSpace(stderr.String()))
	}
	var parsed struct {
		Comments []scComment `json:"comments"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		return nil, errors.Wrap(err, "read shellcheck output")
	}
	return parsed.Comments, nil
}

func scFinding(s *Script, c scComment) model.Finding {
	return model.Finding{
		Rule: model.RuleShellCheck, File: s.Rel, Package: s.Dir, Func: s.FuncAt(c.Line),
		Line: c.Line, EndLine: c.EndLine, Value: 1,
		Message: fmt.Sprintf("SC%d (%s): %s", c.Code, c.Level, c.Message),
	}
}
