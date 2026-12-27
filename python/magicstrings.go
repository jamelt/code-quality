package python

import (
	"encoding/json"
	"os/exec"

	"github.com/pkg/errors"

	"codequality/measured"
	"codequality/model"
)

// stringComparisons runs Ruff's comparison rule for strings only, leaving
// the existing numeric check and its settings independent.
func (c *checker) stringComparisons() ([]model.Finding, error) {
	r := &c.cfg.Python.Rules.MagicStrings
	paths := c.fs.Paths(func(f *measured.Source) bool { return c.applies(r, f.Rel) })
	if len(paths) == 0 {
		return nil, nil
	}
	items, err := c.runStringComparisons(paths, r.Allow)
	if err != nil {
		return nil, err
	}
	var out []model.Finding
	for _, item := range items {
		f := c.fs.Lookup(c.p.dir, item.Filename)
		if f == nil {
			return nil, errors.Errorf("ruff reported a file it was not given: %s", item.Filename)
		}
		if item.Code == nil || *item.Code != "PLR2004" {
			return nil, errors.Errorf("ruff reported an unselected rule in %s: %s", f.Rel, item.Message)
		}
		fd := measured.Finding(model.Finding{Rule: model.RuleMagicStrings, File: f.Rel,
			Line: item.Location.Row, EndLine: item.EndLocation.Row, Value: 1,
			KeyDetail: "comparison:" + item.Message, Message: item.Message + " (PLR2004)"})
		out = append(out, c.inFunc(fd))
	}
	return out, nil
}

func (c *checker) runStringComparisons(paths, allow []string) ([]ruffItem, error) {
	bin, err := c.p.tool("ruff")
	if err != nil {
		return nil, err
	}
	args := []string{"check", "--isolated", "--select", "PLR2004",
		"--config", `lint.pylint.allow-magic-value-types=["int","float","complex","bytes"]`}
	if len(allow) > 0 {
		values, _ := json.Marshal(allow)
		args = append(args, "--config", "lint.pylint.extend-allow-magic-values="+string(values))
	}
	args = append(args, "--target-version", c.p.target, "--output-format", "json", "--exit-zero", "--no-cache", "--")
	cmd := exec.CommandContext(c.ctx, bin, append(args, paths...)...)
	cmd.Dir = c.p.dir
	data, err := run(cmd, "ruff")
	if err != nil {
		return nil, err
	}
	var items []ruffItem
	return items, errors.Wrap(json.Unmarshal(data, &items), "read ruff output")
}
