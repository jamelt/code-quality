package python

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pkg/errors"

	"codequality/config"
	"codequality/measured"
	"codequality/shell"
)

// project is one uv project: its directory, environment and target Python.
type project struct {
	dir    string // absolute
	rel    string // relative to the root, "." for the root itself
	env    string // absolute virtual environment directory
	target string // ruff target version, such as py312
}

var requiresPython = regexp.MustCompile(`^\s*requires-python\s*=\s*["']([^"']*)["']`)

// openProject checks that rel is a uv project with a synced environment.
func openProject(root, rel string) (*project, error) {
	dir := filepath.Join(root, filepath.FromSlash(rel))
	target, err := targetVersion(dir, rel)
	if err != nil {
		return nil, err
	}
	env := os.Getenv("UV_PROJECT_ENVIRONMENT")
	switch {
	case env == "":
		env = filepath.Join(dir, ".venv")
	case !filepath.IsAbs(env):
		env = filepath.Join(dir, env)
	}
	return &project{dir: dir, rel: rel, env: env, target: target}, nil
}

// neededTools are the environment's programs the enabled rules run; jscpd
// only when no fallback copy (front end, make tools, PATH) exists.
func neededTools(cfg *config.Config, root string) []string {
	rs := &cfg.Python.Rules
	need := []string{"python"}
	if rs.EarlyReturn.Enabled || rs.CommentedCode.Enabled || rs.TestAssert.Enabled || rs.MagicStrings.Enabled {
		need = append(need, "ruff")
	}
	if rs.Gocognit.Enabled {
		need = append(need, "complexipy")
	}
	if rs.Dupl.Enabled && shell.JscpdIn(root, cfg.Frontend.Projects) == "" {
		need = append(need, "jscpd")
	}
	if rs.Deadcode.Enabled {
		need = append(need, "vulture")
	}
	return need
}

// requireTools checks every needed program at once, so a new project learns
// its whole setup from one error.
func (p *project) requireTools(names []string) error {
	var missing []string
	for _, name := range names {
		if _, err := p.tool(name); err != nil && name != "python" {
			missing = append(missing, name)
		}
	}
	if _, err := os.Stat(p.env); err != nil {
		return errors.Errorf("python project %s: no virtual environment at %s; run in %s: %s",
			p.rel, p.env, p.rel, setup(missing))
	}
	if _, err := p.tool("python"); err != nil {
		return err
	}
	if len(missing) == 0 {
		return nil
	}
	return errors.Errorf("python project %s: %s not in %s (code-quality uses the versions uv.lock pins); run in %s: %s",
		p.rel, strings.Join(missing, ", "), p.env, p.rel, setup(missing))
}

func setup(missing []string) string {
	if len(missing) == 0 {
		return "uv sync"
	}
	return "uv add --dev " + strings.Join(missing, " ") + " && uv sync"
}

// targetVersion reads the lower bound of project.requires-python, as pyXY.
func targetVersion(dir, rel string) (string, error) {
	f, err := os.Open(filepath.Join(dir, "pyproject.toml"))
	if err != nil {
		return "", errors.Errorf("python project %s: no pyproject.toml", rel)
	}
	defer f.Close()
	section := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			section = line
			continue
		}
		if m := requiresPython.FindStringSubmatch(line); m != nil && section == "[project]" {
			if v := lowerBound(m[1]); v != "" {
				return v, nil
			}
		}
	}
	return "", errors.Errorf("python project %s: project.requires-python not set in pyproject.toml", rel)
}

var versionNumber = regexp.MustCompile(`(\d+)\.(\d+)`)

// lowerBound turns ">=3.12" or "~=3.11.2" into py312, py311.
func lowerBound(spec string) string {
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "<") || strings.HasPrefix(part, "!=") {
			continue
		}
		if m := versionNumber.FindStringSubmatch(part); m != nil {
			return "py" + m[1] + m[2]
		}
	}
	return ""
}

// tool is a program in the project's environment. code-quality uses the
// version uv.lock pins and never falls back to PATH or uv run.
func (p *project) tool(name string) (string, error) {
	bin := filepath.Join(p.env, "bin", name)
	if info, err := os.Stat(bin); err == nil && !info.IsDir() {
		return bin, nil
	}
	if name == "python" {
		return "", errors.Errorf("python project %s: %s is missing; run \"uv sync\" in %s", p.rel, bin, p.rel)
	}
	return "", errors.Errorf("python project %s: %s is not in %s (code-quality uses the version uv.lock pins): "+
		"uv add --dev %s && uv sync", p.rel, name, p.env, name)
}

// findFiles lists the project's Python files in scope.
func findFiles(cfg *config.Config, root string, p *project) ([]measured.Source, error) {
	var out []measured.Source
	err := filepath.WalkDir(p.dir, func(abs string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := measured.SlashRel(root, abs)
		if d.IsDir() {
			if abs != p.dir && skippedDir(cfg, d.Name(), rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".py") {
			return nil
		}
		if cfg.Excluded(rel) || cfg.Python.Excluded(rel) {
			return nil
		}
		out = append(out, measured.Source{Rel: rel, Abs: abs, Mod: measured.SlashRel(p.dir, abs), Test: cfg.Python.IsTest(rel)})
		return nil
	})
	return out, errors.Wrapf(err, "find python files in %s", p.rel)
}

// skippedDir reports whether a directory below the project holds no files
// to check: hidden, a cache or node_modules, or excluded by the settings.
func skippedDir(cfg *config.Config, name, rel string) bool {
	if strings.HasPrefix(name, ".") || name == "__pycache__" || name == "node_modules" {
		return true
	}
	return cfg.Excluded(rel+"/") || cfg.Python.Excluded(rel+"/")
}
