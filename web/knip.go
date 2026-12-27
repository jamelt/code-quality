package web

import (
	"encoding/json"
	"fmt"
	"path"

	"github.com/pkg/errors"

	"codequality/model"
)

// knipReport is the part of knip's JSON report the checker reads; paths are
// relative to the project directory.
type knipReport struct {
	Issues []struct {
		File            string     `json:"file"`
		Files           []knipItem `json:"files"`
		Exports         []knipItem `json:"exports"`
		Types           []knipItem `json:"types"`
		Dependencies    []knipItem `json:"dependencies"`
		DevDependencies []knipItem `json:"devDependencies"`
	} `json:"issues"`
}

type knipItem struct {
	Name string `json:"name"`
	Line int    `json:"line"`
}

// deadcode runs knip in the project: unused files, exports, types and
// dependencies, as report-only findings. knip finds its entry points from
// the project's own build and test configs.
func (c *checker) deadcode(project string) ([]model.Finding, error) {
	cfg := c.cfg
	r := &cfg.Frontend.Rules.Deadcode
	if !r.Enabled {
		return nil, nil
	}
	out, err := c.runTool(path.Join(c.opts.Root, project), "knip", "--reporter", "json", "--no-progress", "--no-exit-code")
	if err != nil {
		return nil, err
	}
	var rep knipReport
	if err := json.Unmarshal(out, &rep); err != nil {
		return nil, errors.Wrap(err, "parse knip report")
	}
	var fs []model.Finding
	for _, is := range rep.Issues {
		rel := path.Join(project, is.File)
		if excluded(cfg, rel) || !newFile(File{Rel: rel, Project: project}, cfg).checkedBy(r) {
			continue
		}
		add := func(items []knipItem, what string) {
			for _, it := range items {
				fs = append(fs, deadFinding(rel, it, what))
			}
		}
		add(is.Files, "file")
		add(is.Exports, "export")
		add(is.Types, "exported type")
		add(is.Dependencies, "dependency")
		add(withoutOwnTools(is.DevDependencies), "devDependency")
	}
	return fs, nil
}

func deadFinding(rel string, it knipItem, what string) model.Finding {
	fd := model.Finding{
		Rule: model.RuleDeadcode, File: rel, Package: path.Dir(rel), Line: max(1, it.Line), Value: 1,
		Message: fmt.Sprintf("unused %s %s", what, it.Name),
	}
	if what != "file" {
		fd.Func = it.Name
	}
	return fd
}

// ownTools are the packages code-quality runs from the project's
// node_modules: knip cannot see that use, so they are not unused.
var ownTools = map[string]bool{
	"eslint": true, "typescript-eslint": true, "eslint-plugin-vue": true,
	"jscpd": true, "knip": true,
}

func withoutOwnTools(items []knipItem) []knipItem {
	var out []knipItem
	for _, it := range items {
		if !ownTools[it.Name] {
			out = append(out, it)
		}
	}
	return out
}
