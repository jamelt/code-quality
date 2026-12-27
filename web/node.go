package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pkg/errors"
)

// runnerFiles are the Node runner and its local rules; each run writes them
// to a temporary directory, so nothing lands in the project.
//
//go:embed node/*.mjs
var runnerFiles embed.FS

// lintSpec is what the runner reads on stdin.
type lintSpec struct {
	Project string                     `json:"project"` // where packages load from
	Cwd     string                     `json:"cwd"`
	Files   []string                   `json:"files"`
	Rules   map[string]json.RawMessage `json:"rules"`
	// ProjectRules are the project's own rule modules.
	ProjectRules []projectRuleSpec `json:"projectRules"`
}

// lintOutput is what the runner prints.
type lintOutput struct {
	Files  []lintFile  `json:"files"`
	Errors []lintError `json:"errors"`
}

type lintFile struct {
	File     string       `json:"file"`
	Findings []lintResult `json:"findings"`
	Funcs    []span       `json:"funcs"`
	Exports  []string     `json:"exports"`
	Stores   bool         `json:"stores"`
	Layout   []section    `json:"layout"` // nil unless <script setup>
	Comments []comment    `json:"comments"`
}

// comment is one comment with what precedes it on its line.
type comment struct {
	Line int    `json:"line"`
	Text string `json:"text"`
	Code string `json:"code"`
}

type lintResult struct {
	Rule      string `json:"rule"`
	Line      int    `json:"line"`
	EndLine   int    `json:"endLine"`
	Func      string `json:"func"`
	Value     int    `json:"value"`
	Limit     int    `json:"limit"`
	Message   string `json:"message"`
	KeyDetail string `json:"keyDetail"`
}

type span struct {
	Name    string `json:"name"`
	Line    int    `json:"line"`
	EndLine int    `json:"endLine"`
}

type section struct {
	Section string `json:"section"`
	Line    int    `json:"line"`
}

type lintError struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// requireNodeModules fails early, with the fix, when the project's packages
// are not installed.
func requireNodeModules(projectDir string) error {
	if _, err := os.Stat(filepath.Join(projectDir, "node_modules")); err != nil {
		return errors.Errorf("web: %s has no node_modules; run npm install there", projectDir)
	}
	return nil
}

// missingPackage finds the package Node could not import.
var missingPackage = regexp.MustCompile(`Cannot find (?:package|module) '([^']+)'`)

// runLint runs the embedded runner with node.
func runLint(ctx context.Context, spec lintSpec) (*lintOutput, error) {
	dir, err := writeRunner()
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in, err := json.Marshal(spec)
	if err != nil {
		return nil, errors.Wrap(err, "encode lint spec")
	}
	cmd := exec.CommandContext(ctx, "node", filepath.Join(dir, "lint.mjs"))
	cmd.Dir = spec.Cwd
	cmd.Stdin = bytes.NewReader(in)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if m := missingPackage.FindStringSubmatch(stderr.String()); err != nil && m != nil {
		return nil, errors.Errorf("web: %s lacks the npm package %s; run npm install -D %s there", spec.Project, m[1], m[1])
	}
	if err != nil {
		return nil, errors.Wrapf(err, "eslint runner: %s", strings.TrimSpace(stderr.String()))
	}
	var res lintOutput
	return &res, errors.Wrap(json.Unmarshal(out, &res), "read eslint runner output")
}

func writeRunner() (string, error) {
	dir, err := os.MkdirTemp("", "codequality-web-")
	if err != nil {
		return "", errors.Wrap(err, "runner directory")
	}
	sub, err := fs.Sub(runnerFiles, "node")
	if err != nil {
		return "", errors.Wrap(err, "runner files")
	}
	return dir, errors.Wrap(os.CopyFS(dir, sub), "write runner")
}
