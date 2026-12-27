package python

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/pkg/errors"

	"codequality/measured"
	"codequality/model"
	"codequality/shell"
)

// ruffRules maps the ruff codes code-quality selects to its own rules.
var ruffRules = map[string]string{
	"ERA001": model.RuleCommentedCode,
	"RET505": model.RuleEarlyReturn, "RET506": model.RuleEarlyReturn,
	"RET507": model.RuleEarlyReturn, "RET508": model.RuleEarlyReturn,
	"PT009": model.RuleTestAssert, "PT027": model.RuleTestAssert,
	"PLR2004": model.RuleMnd,
	"S110":    model.RuleSwallowed, "S112": model.RuleSwallowed, "BLE001": model.RuleSwallowed,
}

type ruffItem struct {
	Code     *string `json:"code"`
	Filename string  `json:"filename"`
	Message  string  `json:"message"`
	Location struct {
		Row int `json:"row"`
	} `json:"location"`
	EndLocation struct {
		Row int `json:"row"`
	} `json:"end_location"`
}

// ruffFindings turns ruff's diagnostics into findings; consecutive
// commented-out lines become one finding valued at their line count.
func (c *checker) ruffFindings() ([]model.Finding, error) {
	items, err := c.runRuff()
	if err != nil {
		return nil, err
	}
	var out []model.Finding
	commented := map[string][]int{}
	for _, it := range items {
		hit, err := c.ruffTarget(it)
		switch {
		case err != nil:
			return nil, err
		case hit == nil:
		case hit.rule == model.RuleCommentedCode:
			commented[hit.f.Rel] = append(commented[hit.f.Rel], it.Location.Row)
		default:
			fd := measured.Finding(model.Finding{Rule: hit.rule, File: hit.f.Rel, Line: it.Location.Row, Value: 1, Message: it.Message + " (" + *it.Code + ")"})
			out = append(out, c.inFunc(fd))
		}
	}
	cc, err := c.commentedCode(commented)
	return append(out, cc...), err
}

// runRuff runs the project's ruff with code-quality's own rule selection,
// ignoring the project's ruff settings so they cannot change the verdict.
func (c *checker) runRuff() ([]ruffItem, error) {
	paths := c.fs.Paths(func(*measured.Source) bool { return true })
	if len(paths) == 0 {
		return nil, nil
	}
	bin, err := c.p.tool("ruff")
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(ruffRules))
	for code := range ruffRules {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	args := []string{"check", "--isolated", "--select", strings.Join(codes, ","), "--target-version", c.p.target,
		"--output-format", "json", "--exit-zero", "--no-cache", "--"}
	cmd := exec.CommandContext(c.ctx, bin, append(args, paths...)...)
	cmd.Dir = c.p.dir
	out, err := run(cmd, "ruff")
	if err != nil {
		return nil, err
	}
	var items []ruffItem
	return items, errors.Wrap(json.Unmarshal(out, &items), "read ruff output")
}

func run(cmd *exec.Cmd, name string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.Wrapf(err, "%s: %s", name, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// ruffHit is a diagnostic's file and code-quality rule.
type ruffHit struct {
	f    *measured.Source
	rule string
}

// ruffTarget checks a diagnostic and returns its file and rule, or nil when
// the rule does not apply to that file.
func (c *checker) ruffTarget(it ruffItem) (*ruffHit, error) {
	if it.Code == nil || ruffRules[*it.Code] == "" {
		return nil, errors.Errorf("ruff reported an unselected rule %v in %s", it.Code, it.Filename)
	}
	f := c.fs.Lookup(c.p.dir, it.Filename)
	if f == nil {
		return nil, errors.Errorf("ruff reported a file it was not given: %s", it.Filename)
	}
	rule := ruffRules[*it.Code]
	if !c.applies(c.cfg.Python.Rules.Get(rule), f.Rel) || (rule == model.RuleTestAssert && !f.Test) {
		return nil, nil
	}
	return &ruffHit{f: f, rule: rule}, nil
}

// commentedCode merges each file's commented-out rows into spans, leaving
// out lines whose comment matches an allow pattern (tool directives).
func (c *checker) commentedCode(rows map[string][]int) ([]model.Finding, error) {
	allow := c.cfg.Python.Rules.CommentedCode.AllowPatterns()
	var out []model.Finding
	for rel, rs := range rows {
		data, err := os.ReadFile(c.fs.ByRel(rel).Abs)
		if err != nil {
			return nil, errors.Wrap(err, "read "+rel)
		}
		lines := strings.Split(string(data), "\n")
		skip := func(row int) bool { return allowed(strings.TrimSpace(lines[row-1]), allow) }
		comment := func(row int) bool { return strings.HasPrefix(strings.TrimSpace(lines[row-1]), "#") }
		for _, g := range spans(rs, skip, comment) {
			n := g[1] - g[0] + 1
			fd := c.inFunc(measured.Finding(model.Finding{Rule: model.RuleCommentedCode, File: rel, Line: g[0], Value: n,
				Message: fmt.Sprintf("%d lines of commented-out code; delete them (version control keeps the history)", n)}))
			fd.EndLine = g[1]
			out = append(out, fd)
		}
	}
	return out, nil
}

// spans merges rows into [first, last] pairs, skipping rows skip accepts.
// Rows join when only comment lines separate them, so one commented-out
// block is one finding even where ERA001 passes over a line of it (a bare
// "# if x:" or "# else:").
func spans(rows []int, skip, comment func(int) bool) [][2]int {
	sort.Ints(rows)
	var out [][2]int
	joins := func(last, row int) bool {
		for r := last + 1; r < row; r++ {
			if !comment(r) {
				return false
			}
		}
		return true
	}
	for _, row := range rows {
		switch n := len(out); {
		case skip(row):
		case n > 0 && joins(out[n-1][1], row):
			out[n-1][1] = row
		default:
			out = append(out, [2]int{row, row})
		}
	}
	return out
}

func allowed(line string, allow []*regexp.Regexp) bool {
	for _, re := range allow {
		if re.MatchString(line) {
			return true
		}
	}
	return false
}

type complexipyItem struct {
	Path       string `json:"path"`
	Complexity int    `json:"complexity"`
	LineStart  int    `json:"line_start"`
	LineEnd    int    `json:"line_end"`
}

// cognitiveFindings runs complexipy, the SonarSource cognitive-complexity
// implementation, and reports functions over the limit under the helper's
// function names, at the def line as Go does.
func (c *checker) cognitiveFindings() ([]model.Finding, error) {
	r := &c.cfg.Python.Rules.Gocognit
	paths := c.fs.Paths(func(f *measured.Source) bool { return c.applies(r, f.Rel) })
	if len(paths) == 0 {
		return nil, nil
	}
	bin, err := c.p.tool("complexipy")
	if err != nil {
		return nil, err
	}
	args := append(paths, "--output-format", "json", "--output", "-", "--ignore-complexity", "--quiet", "--cache-dir", toolCache("complexipy"))
	cmd := exec.CommandContext(c.ctx, bin, args...)
	cmd.Dir = c.p.dir
	out, err := run(cmd, "complexipy")
	if err != nil {
		return nil, err
	}
	var items []complexipyItem
	if err := json.Unmarshal(jsonPart(out), &items); err != nil {
		return nil, errors.Wrap(err, "read complexipy output")
	}
	var found []model.Finding
	for _, it := range items {
		if it.Complexity <= r.MinComplexity {
			continue
		}
		f := c.fs.Lookup(c.p.dir, it.Path)
		if f == nil {
			return nil, errors.Errorf("complexipy reported a file it was not given: %s", it.Path)
		}
		fd := measured.Finding(model.Finding{Rule: model.RuleCognitive, File: f.Rel, Line: it.LineStart, EndLine: it.LineEnd,
			Value: it.Complexity, Limit: r.MinComplexity,
			Message: fmt.Sprintf("cognitive complexity %d (> %d)", it.Complexity, r.MinComplexity)})
		if fn := c.byFile[f.Rel].FuncAt(it.LineStart); fn != nil {
			fd.Func, fd.Line, fd.EndLine = fn.Qualname, fn.Line, fn.End
		}
		found = append(found, fd)
	}
	return found, nil
}

// toolCache is a per-user cache directory for a tool, so checking a
// repository never writes into it.
func toolCache(tool string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "code-quality", tool)
}

// jsonPart drops anything a tool prints before its JSON document.
func jsonPart(out []byte) []byte {
	if i := bytes.IndexAny(out, "[{"); i > 0 {
		return out[i:]
	}
	return out
}

// dupFindings runs jscpd on copies of the files in scope, named <n>.py so
// clones map back to their files.
func (c *checker) dupFindings() ([]model.Finding, error) {
	r := &c.cfg.Python.Rules.Dupl
	var files []*measured.Source
	all := c.fs.All()
	for i := range all {
		if c.applies(r, all[i].Rel) {
			files = append(files, &all[i])
		}
	}
	if len(files) < 2 {
		return nil, nil
	}
	bin, err := c.jscpd()
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "codequality-pydupl-")
	if err != nil {
		return nil, errors.Wrap(err, "temp dir for jscpd")
	}
	defer os.RemoveAll(tmp)
	if err := copyNumbered(files, tmp); err != nil {
		return nil, err
	}
	clones, err := shell.Jscpd{Bin: bin, Format: "python", MinTokens: r.Threshold}.Run(tmp)
	if err != nil {
		return nil, err
	}
	var out []model.Finding
	for _, cl := range clones {
		if fd, ok := cloneFinding(files, cl); ok {
			out = append(out, fd)
		}
	}
	return out, nil
}

// jscpd is the project's jscpd, else the one the shell checker would use.
func (c *checker) jscpd() (string, error) {
	bin, err := c.p.tool("jscpd")
	if err == nil {
		return bin, nil
	}
	if bin = shell.JscpdIn(c.root, c.cfg.Frontend.Projects); bin != "" {
		return bin, nil
	}
	return "", errors.Wrap(err, "jscpd is also not in a front-end project, code-quality's tools (make tools) or PATH")
}

func copyNumbered(files []*measured.Source, dir string) error {
	for i, f := range files {
		data, err := os.ReadFile(f.Abs)
		if err != nil {
			return errors.Wrap(err, "copy for jscpd")
		}
		if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(i)+".py"), data, 0o600); err != nil {
			return errors.Wrap(err, "copy for jscpd")
		}
	}
	return nil
}

func cloneFinding(files []*measured.Source, cl shell.Clone) (model.Finding, bool) {
	here, there := fileOf(files, cl.FirstFile.Name), fileOf(files, cl.SecondFile.Name)
	if here == nil || there == nil {
		return model.Finding{}, false
	}
	a, b := cl.FirstFile, cl.SecondFile
	return measured.Finding(model.Finding{Rule: model.RuleDuplicate, File: here.Rel, Line: a.Start, EndLine: a.End, Value: a.End - a.Start + 1,
		Message: fmt.Sprintf("lines %d-%d duplicate %s:%d-%d", a.Start, a.End, there.Rel, b.Start, b.End)}), true
}

func fileOf(files []*measured.Source, name string) *measured.Source {
	i, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(name), ".py"))
	if err != nil || i < 0 || i >= len(files) {
		return nil
	}
	return files[i]
}

var (
	vultureLine = regexp.MustCompile(`^(.+):(\d+): (unused (?:function|method|class) '[^']+'|unreachable code after '[^']+') \((\d+)% confidence, (\d+) lines?\)$`)
	vultureSkip = regexp.MustCompile(`: unused (import|variable|attribute|property|argument) `)
)

// deadFindings runs vulture (opt-in): unused functions, methods and classes,
// and unreachable code, valued at their size in lines.
func (c *checker) deadFindings() ([]model.Finding, error) {
	r := &c.cfg.Python.Rules.Deadcode
	paths := c.fs.Paths(func(f *measured.Source) bool { return c.applies(r, f.Rel) })
	if len(paths) == 0 {
		return nil, nil
	}
	bin, err := c.p.tool("vulture")
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(c.ctx, bin, append([]string{"--min-confidence", "60", "--sort-by-size"}, paths...)...)
	cmd.Dir = c.p.dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 3) {
		return nil, errors.Wrapf(err, "vulture: %s", strings.TrimSpace(stderr.String()))
	}
	var found []model.Finding
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" || vultureSkip.MatchString(line) {
			continue
		}
		fd, err := c.vultureFinding(line)
		if err != nil {
			return nil, err
		}
		found = append(found, fd)
	}
	return found, nil
}

func (c *checker) vultureFinding(line string) (model.Finding, error) {
	m := vultureLine.FindStringSubmatch(line)
	if m == nil {
		return model.Finding{}, errors.Errorf("vulture: unexpected output line %q", line)
	}
	f := c.fs.Lookup(c.p.dir, m[1])
	if f == nil {
		return model.Finding{}, errors.Errorf("vulture reported a file it was not given: %s", m[1])
	}
	ln, _ := strconv.Atoi(m[2])
	size, _ := strconv.Atoi(m[5])
	return measured.Finding(model.Finding{Rule: model.RuleDeadcode, File: f.Rel, Line: ln, EndLine: ln + size - 1, Value: size,
		Message: m[3] + " (" + m[4] + "% confidence)"}), nil
}
