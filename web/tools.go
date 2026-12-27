package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pkg/errors"

	"codequality/config"
	"codequality/model"
)

// cpdReport is the part of jscpd's JSON report the checker reads.
type cpdReport struct {
	Duplicates []struct {
		Lines      int      `json:"lines"`
		FirstFile  cpdRange `json:"firstFile"`
		SecondFile cpdRange `json:"secondFile"`
	} `json:"duplicates"`
}

type cpdRange struct {
	Name  string `json:"name"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// duplicates runs jscpd over the files the rule applies to and reports
// each clone once, pointing at the next copy, as the Go dupl rule does.
func (c *checker) duplicates(projectDir string, files []*File, r *config.Rule) ([]model.Finding, error) {
	if !r.Enabled {
		return nil, nil
	}
	byAbs := map[string]*File{}
	var args []string
	for _, f := range files {
		if f.checkedBy(r) {
			byAbs[f.Abs] = f
			args = append(args, f.Abs)
		}
	}
	if len(args) < 2 {
		return nil, nil
	}
	rep, err := c.runCPD(projectDir, r.Threshold, args)
	if err != nil {
		return nil, err
	}
	var out []model.Finding
	for _, d := range rep.Duplicates {
		f, other := byAbs[d.FirstFile.Name], byAbs[d.SecondFile.Name]
		if f == nil || other == nil {
			continue
		}
		msg := fmt.Sprintf("lines %d-%d duplicate %s:%d-%d", d.FirstFile.Start, d.FirstFile.End, other.Rel, d.SecondFile.Start, d.SecondFile.End)
		out = append(out, f.finding(model.Finding{
			Rule: model.RuleDuplicate, Line: d.FirstFile.Start, EndLine: d.FirstFile.End,
			Value: d.FirstFile.End - d.FirstFile.Start + 1, Message: msg,
		}))
	}
	return out, nil
}

func (c *checker) runCPD(projectDir string, tokens int, files []string) (*cpdReport, error) {
	dir, err := os.MkdirTemp("", "codequality-cpd-")
	if err != nil {
		return nil, errors.Wrap(err, "jscpd output directory")
	}
	defer os.RemoveAll(dir)
	args := append([]string{"-k", strconv.Itoa(tokens), "-r", "json,silent", "-o", dir, "--absolute"}, files...)
	if _, err := c.runTool(projectDir, "jscpd", args...); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "jscpd-report.json"))
	if err != nil {
		return nil, errors.Wrap(err, "read jscpd report")
	}
	var rep cpdReport
	return &rep, errors.Wrap(json.Unmarshal(data, &rep), "parse jscpd report")
}

// runTool runs a binary from the project's node_modules/.bin.
func (c *checker) runTool(projectDir, name string, args ...string) ([]byte, error) {
	bin := filepath.Join(projectDir, "node_modules", ".bin", name)
	if _, err := os.Stat(bin); err != nil {
		return nil, errors.Errorf("web: %s lacks the npm package %s; run npm install -D %s there", projectDir, name, name)
	}
	cmd := exec.CommandContext(c.ctx, bin, args...)
	cmd.Dir = projectDir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	return out, errors.Wrapf(err, "%s: %s", name, strings.TrimSpace(stderr.String()))
}
