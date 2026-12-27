package java

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pkg/errors"

	"codequality/base"
	"codequality/measured"
	"codequality/model"
)

// pmdVersion is the release make java-tools installs.
const pmdVersion = "7.30.0"

//go:embed ruleset.xml
var ruleset string

var pmdBanner = regexp.MustCompile(`(?m)^PMD (\d+)\.\S*`)

// FindPMD is code-quality's own PMD (make java-tools), else the one on PATH.
func FindPMD(ctx context.Context) (string, error) {
	bin := filepath.Join(base.ToolsDir(), "pmd-bin-"+pmdVersion, "bin", "pmd")
	if _, err := os.Stat(bin); err != nil {
		if bin, err = exec.LookPath("pmd"); err != nil {
			return "", errors.New("checking Java needs PMD 7: run make java-tools in the code-quality checkout, or brew install pmd")
		}
	}
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return "", errors.Wrapf(err, "%s --version", bin)
	}
	if m := pmdBanner.FindSubmatch(out); m == nil || string(m[1]) != "7" {
		return "", errors.Errorf("%s is not PMD 7: run make java-tools in the code-quality checkout", bin)
	}
	return bin, nil
}

// pmdViolation is one violation of PMD's JSON report, suppressed ones too.
type pmdViolation struct {
	File    string
	Line    int
	Column  int
	Rule    string
	Message string
}

type pmdFile struct {
	Filename   string `json:"filename"`
	Violations []struct {
		Line    int    `json:"beginline"`
		Column  int    `json:"begincolumn"`
		Rule    string `json:"rule"`
		Message string `json:"description"`
	} `json:"violations"`
}

type pmdError struct {
	Filename string `json:"filename"`
	Rule     string `json:"rule"`
	Message  string `json:"message"`
}

// parsePMD reads a JSON report. What @SuppressWarnings hid counts like any
// other violation, and a file PMD could not process stops the run.
func parsePMD(data []byte) ([]pmdViolation, error) {
	var report struct {
		Files               []pmdFile  `json:"files"`
		Suppressed          []pmdFile  `json:"suppressedViolations"`
		ProcessingErrors    []pmdError `json:"processingErrors"`
		ConfigurationErrors []pmdError `json:"configurationErrors"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, errors.Wrap(err, "read PMD report")
	}
	if errs := append(report.ProcessingErrors, report.ConfigurationErrors...); len(errs) > 0 {
		return nil, errors.Errorf("PMD could not check %s%s: %s", errs[0].Filename, errs[0].Rule, errs[0].Message)
	}
	var out []pmdViolation
	for _, f := range append(report.Files, report.Suppressed...) {
		for _, v := range f.Violations {
			out = append(out, pmdViolation{File: f.Filename, Line: v.Line, Column: v.Column, Rule: v.Rule, Message: v.Message})
		}
	}
	return out, nil
}

// toolRun is one run of PMD and CPD over copies of the files in a
// temporary directory.
type toolRun struct {
	*checker
	bin    string
	dir    string
	copies toolCopies
}

// named puts the repository's file names in place of the copies' in what a
// tool said.
func (t *toolRun) named(said string) string {
	for _, copies := range []*measured.Index{t.copies.pmd, t.copies.cpd} {
		for _, f := range copies.All() {
			said = strings.ReplaceAll(said, f.Abs, f.Rel)
		}
	}
	return said
}

// runPMD runs code-quality's own rules over the copies, ignoring NOPMD
// comments by looking for a marker no source has.
func (t *toolRun) runPMD(files []string) ([]pmdViolation, error) {
	limit := t.cfg.Java.Rules.Gocognit.MinComplexity
	rules := filepath.Join(t.dir, "ruleset.xml")
	if err := os.WriteFile(rules, []byte(strings.Replace(ruleset, "{{level}}", strconv.Itoa(limit+1), 1)), 0o600); err != nil {
		return nil, errors.Wrap(err, "write PMD ruleset")
	}
	marker := make([]byte, 8)
	if _, err := rand.Read(marker); err != nil {
		return nil, errors.Wrap(err, "PMD suppress marker")
	}
	report := filepath.Join(t.dir, "report.json")
	args := []string{"check", "-R", rules, "-f", "json", "-r", report, "--no-cache", "--no-progress",
		"--no-fail-on-violation", "--no-fail-on-error", "--show-suppressed", "--suppress-marker", "CQ-" + hex.EncodeToString(marker)}
	if err := t.tool("check", files, args); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(report)
	if err != nil {
		return nil, errors.Wrap(err, "read PMD report")
	}
	violations, err := parsePMD(data)
	if err != nil {
		return nil, errors.New(t.named(err.Error()))
	}
	return violations, nil
}

// tool runs a PMD command over files, listed in a file.
func (t *toolRun) tool(name string, files, args []string) error {
	list := filepath.Join(t.dir, name+".files")
	if err := os.WriteFile(list, []byte(strings.Join(files, "\n")+"\n"), 0o600); err != nil {
		return errors.Wrap(err, "write PMD file list")
	}
	args = append(args, "--file-list", list)
	if release := t.cfg.Java.Release; release > 0 && name == "check" {
		version := strconv.Itoa(release)
		if release <= 8 {
			version = "1." + version
		}
		args = append(args, "--use-version", "java-"+version)
	}
	cmd := exec.CommandContext(t.ctx, t.bin, args...)
	cmd.Dir = t.dir
	out, err := cmd.CombinedOutput()
	return errors.Wrapf(err, "pmd %s: %s", name, t.named(strings.TrimSpace(string(out))))
}

var (
	cognitiveValue = regexp.MustCompile(`has a cognitive complexity of (\d+)`)
	stoodIn        = regexp.MustCompile(`'` + rewritten + `(\d+)\(`)
)

// ruleFindings are PMD's findings: cognitive complexity and, when asked,
// unused private methods.
func (t *toolRun) ruleFindings() ([]model.Finding, error) {
	rs := &t.cfg.Java.Rules
	files := t.copies.pmd.Paths(func(f *measured.Source) bool {
		return t.cfg.Java.Applies(&rs.Gocognit, f.Rel) || t.cfg.Java.Applies(&rs.Deadcode, f.Rel)
	})
	if len(files) == 0 {
		return nil, nil
	}
	violations, err := t.runPMD(files)
	if err != nil {
		return nil, err
	}
	var out []model.Finding
	for _, v := range violations {
		src := t.copies.pmd.Lookup(t.dir, v.File)
		if src == nil {
			return nil, errors.Errorf("PMD reported a file it was not given: %s", v.File)
		}
		fd, ok, err := t.ruleFinding(t.byFile[src.Rel], v)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, fd)
		}
	}
	return out, nil
}

// ruleFinding is the finding for a violation, on the helper's function at
// its place. An anonymous or local class's method has none, and the function
// around it already counts it; a violation anywhere else is one the run
// would lose, so it stops.
func (t *toolRun) ruleFinding(fm *FileMeasure, v pmdViolation) (model.Finding, bool, error) {
	rs := &t.cfg.Java.Rules
	fn := violationFunction(fm, v)
	if fn == nil {
		if fm.FuncAt(v.Line) != nil {
			return model.Finding{}, false, nil
		}
		return model.Finding{}, false, errors.Errorf("PMD reported %s at %s:%d, in no function the helper measured",
			v.Rule, fm.File, v.Line)
	}
	switch v.Rule {
	case "CognitiveComplexity":
		m := cognitiveValue.FindStringSubmatch(v.Message)
		if m == nil {
			return model.Finding{}, false, errors.Errorf("PMD: unexpected message %q", v.Message)
		}
		value := atoi([]byte(m[1]))
		limit := rs.Gocognit.MinComplexity
		fd := model.Finding{Rule: model.RuleCognitive, Value: value, Limit: limit,
			Message: fmt.Sprintf("cognitive complexity %d (> %d)", value, limit)}
		return measured.FuncFinding(fm.File, fn, fd), t.cfg.Java.Applies(&rs.Gocognit, fm.File) && value > limit, nil
	case "UnusedPrivateMethod":
		fd := model.Finding{Rule: model.RuleDeadcode, Value: fn.End - fn.Line + 1, Message: "unused private method " + fn.Signature}
		return measured.FuncFinding(fm.File, fn, fd), t.cfg.Java.Applies(&rs.Deadcode, fm.File), nil
	}
	return model.Finding{}, false, errors.Errorf("PMD reported an unselected rule %s in %s", v.Rule, fm.File)
}

// violationFunction is the function a violation is on: the one a stand-in
// method presents, else the one named at its line and column.
func violationFunction(fm *FileMeasure, v pmdViolation) *measured.Function {
	name, line, column := "", v.Line, v.Column
	if m := stoodIn.FindStringSubmatch(v.Message); m != nil {
		if i := atoi([]byte(m[1])); i < len(fm.Rewrites) {
			name, line = fm.Rewrites[i].Func, fm.Rewrites[i].Line
		}
	}
	for i := range fm.Functions {
		fn := &fm.Functions[i]
		standsFor := name != "" && fn.Qualname == name && fn.Line <= line && line <= fn.End
		if standsFor || name == "" && fn.Line == line && fn.Column == column {
			return fn
		}
	}
	return nil
}
