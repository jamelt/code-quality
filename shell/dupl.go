package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pkg/errors"

	"codequality/jscpd"
	"codequality/model"
)

// ErrNoJscpd says jscpd is missing; like shellcheck it fails the run
// instead of quietly skipping the duplication check.
var ErrNoJscpd = errors.New("jscpd is not installed: run npm install in a frontend project, " +
	"run make tools in the code-quality checkout (installs it for your user), put jscpd on PATH, or set shell.rules.dupl.enabled: false")

// Clone is one duplicate pair in jscpd's JSON report.
type Clone = jscpd.Clone

// CloneFile is one side of a clone: a file name and its line span.
type CloneFile = jscpd.CloneFile

// JscpdIn finds jscpd where `code-quality web` already installs it, a
// front-end project's node_modules, so a repository's own version wins;
// else in the tool's own node_modules (base.ToolsDir, where make tools puts it);
// else on PATH.
func JscpdIn(root string, projects []string) string {
	for _, p := range projects {
		bin := filepath.Join(root, p, "node_modules", ".bin", "jscpd")
		if info, err := os.Stat(bin); err == nil && !info.IsDir() {
			return bin
		}
	}
	return jscpd.Executable()
}

// duplicates runs jscpd on copies of the scripts named <n>.sh, because
// jscpd picks the language by extension and many scripts have none. Each
// clone is reported once, pointing at the other copy, as the Go dupl rule
// does.
func (c *Checker) duplicates(bin string, scripts []*Script) ([]model.Finding, error) {
	if len(scripts) < 2 {
		return nil, nil
	}
	if bin == "" {
		return nil, ErrNoJscpd
	}
	tmp, err := os.MkdirTemp("", "codequality-sh-")
	if err != nil {
		return nil, errors.Wrap(err, "temp dir for jscpd")
	}
	defer os.RemoveAll(tmp)
	for i, s := range scripts {
		if err := os.WriteFile(filepath.Join(tmp, strconv.Itoa(i)+".sh"), s.Src, 0o600); err != nil {
			return nil, errors.Wrap(err, "copy script for jscpd")
		}
	}
	clones, err := Jscpd{Bin: bin, Format: "bash", MinTokens: c.cfg.Rules.Dupl.Threshold}.Run(tmp)
	if err != nil {
		return nil, err
	}
	var out []model.Finding
	for _, cl := range clones {
		if fd, ok := c.cloneFinding(scripts, cl); ok {
			out = append(out, fd)
		}
	}
	return out, nil
}

// Jscpd is how to run jscpd: the binary, the format (language) of the
// files, and the smallest clone in tokens.
type Jscpd = jscpd.Runner

func (c *Checker) cloneFinding(scripts []*Script, cl Clone) (model.Finding, bool) {
	s, other := scriptOf(scripts, cl.FirstFile.Name), scriptOf(scripts, cl.SecondFile.Name)
	if s == nil || other == nil {
		return model.Finding{}, false
	}
	here, there := cl.FirstFile, cl.SecondFile
	msg := fmt.Sprintf("lines %d-%d duplicate %s:%d-%d", here.Start, here.End, other.Rel, there.Start, there.End)
	fd := s.finding(measured{rule: model.RuleDuplicate, line: here.Start, value: here.End - here.Start + 1}, msg)
	fd.EndLine = here.End
	return fd, true
}

// scriptOf maps a copy's name (<n>.sh) back to its script.
func scriptOf(scripts []*Script, name string) *Script {
	i, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(name), ".sh"))
	if err != nil || i < 0 || i >= len(scripts) {
		return nil
	}
	return scripts[i]
}
