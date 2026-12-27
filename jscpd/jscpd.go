// Package jscpd runs the token clone detector shared by several checkers.
package jscpd

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pkg/errors"

	"codequality/base"
)

// Executable searches the installation from make tools, then PATH.
func Executable() string {
	if tools := base.ToolsDir(); tools != "" {
		bin := filepath.Join(tools, "node_modules", ".bin", "jscpd")
		if info, err := os.Stat(bin); err == nil && !info.IsDir() {
			return bin
		}
	}
	if bin, err := exec.LookPath("jscpd"); err == nil {
		return bin
	}
	return ""
}

// Clone is one duplicate pair.
type Clone struct {
	Lines      int       `json:"lines"`
	FirstFile  CloneFile `json:"firstFile"`
	SecondFile CloneFile `json:"secondFile"`
}

// CloneFile is one side of a clone, including zero-based byte positions
// reported by the native engine.
type CloneFile struct {
	Name     string   `json:"name"`
	Start    int      `json:"start"`
	End      int      `json:"end"`
	StartLoc Location `json:"startLoc"`
	EndLoc   Location `json:"endLoc"`
}

// Location identifies a token boundary.
type Location struct {
	Position int `json:"position"`
}

// Runner selects the tool, source language and token threshold.
type Runner struct {
	Bin, Format string
	MinTokens   int
}

// Run checks copies of source files in dir.
func (j Runner) Run(dir string) ([]Clone, error) {
	return j.RunContext(context.Background(), dir)
}

// RunContext checks copies in dir with optional language-specific flags.
func (j Runner) RunContext(ctx context.Context, dir string, options ...string) ([]Clone, error) {
	report := filepath.Join(dir, "report")
	args := []string{"--min-tokens", strconv.Itoa(j.MinTokens), "--format", j.Format,
		"--reporters", "json,silent", "--output", report}
	args = append(args, options...)
	cmd := exec.CommandContext(ctx, j.Bin, append(args, ".")...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, errors.Wrapf(err, "jscpd: %s", strings.TrimSpace(stderr.String()))
	}
	data, err := os.ReadFile(filepath.Join(report, "jscpd-report.json"))
	if err != nil {
		return nil, errors.Wrap(err, "read jscpd report")
	}
	var parsed struct {
		Duplicates []Clone `json:"duplicates"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, errors.Wrap(err, "parse jscpd report")
	}
	return parsed.Duplicates, nil
}
