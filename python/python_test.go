package python

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/base"
	"codequality/config"
	"codequality/measured"
	"codequality/model"
)

const sample = `"""Module doc."""
from . import sibling
from ..up import thing
import os.path


class Store:
    """The store."""

    def __init__(self, db, cache):
        self.db = db
        self.cache = cache

    def get(self, key):
        return self.db.get(key)

    def put(self, key, value):
        return self.db.put(key, value)

    def delete(self, key):
        return self.db.delete(key)

    def set_client(self, client: "HttpClient"):
        self.client = client


def run(a, b, c, d, *, verbose: bool = False):
    # one
    # two
    if verbose:
        if a:
            if b:
                pass
        elif c:
            pass
        else:
            pass
    return a, b, c
`

const jscpdNone = `while [ $# -gt 0 ]; do [ "$1" = --output ] && out=$2; shift; done
mkdir -p "$out" && echo '{"duplicates": []}' > "$out/jscpd-report.json"
`

func TestHelperMeasuresLikeTheGoRules(t *testing.T) {
	root := pythonProject(t, map[string]string{"src/pkg/a.py": sample}, quietTools())
	p, err := openProject(root, ".")
	require.NoError(t, err)
	assert.Equal(t, "py311", p.target)
	m, err := measure(context.Background(), p, []measured.Source{{Rel: "src/pkg/a.py", Abs: filepath.Join(root, "src/pkg/a.py"), Mod: "src/pkg/a.py"}})
	require.NoError(t, err)
	require.Len(t, m.Files, 1)
	fm := m.Files[0]

	var mods []string
	for _, imp := range fm.Imports {
		mods = append(mods, imp.Module)
	}
	assert.Equal(t, []string{"pkg", "up", "os.path"}, mods, "relative imports resolve without the src/ directory")

	run := fm.Functions[len(fm.Functions)-1]
	assert.Equal(t, "run", run.Qualname)
	assert.Equal(t, 5, run.Params, "keyword-only parameters count")
	assert.Equal(t, 3, run.Results)
	assert.Equal(t, []string{"verbose"}, run.Flags)
	assert.Equal(t, 2, run.Comments)
	require.Len(t, run.Nestif, 1)
	assert.Equal(t, 5, run.Nestif[0].Value, "nested if +1, its nested if +2, elif +1, else +1 (nestif's algorithm)")

	get := fm.Functions[1]
	assert.Equal(t, "Store.get", get.Qualname)
	assert.Equal(t, 1, get.Params, "self is the receiver, not a parameter")

	require.Len(t, fm.Classes, 1)
	store := fm.Classes[0]
	assert.Equal(t, map[string]string{"get": "db", "put": "db", "delete": "db"}, store.Forwards)
	require.Len(t, store.Setters, 1)
	assert.Equal(t, "HttpClient", store.Setters[0].Type)
}

// quietTools report nothing: ruff and complexipy print empty lists, jscpd an
// empty report.
func quietTools() map[string]string {
	return map[string]string{
		"ruff":       "echo '[]'\n",
		"complexipy": "echo '[]'\n",
		"jscpd":      jscpdNone,
	}
}

// pythonProject writes a uv-shaped project: pyproject.toml, files, and a
// .venv whose python is the system python3 and whose other tools are the
// given scripts.
func pythonProject(t *testing.T, files map[string]string, tools map[string]string) string {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not on PATH")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	files["pyproject.toml"] = "[project]\nname = \"x\"\nrequires-python = \">=3.11\"\n"
	for rel, body := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644))
	}
	bin := filepath.Join(root, ".venv", "bin")
	require.NoError(t, os.MkdirAll(bin, 0o755))
	require.NoError(t, os.Symlink(py, filepath.Join(bin, "python")))
	for name, script := range tools {
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script), 0o755))
	}
	return root
}

func TestHelperReportsSyntaxErrors(t *testing.T) {
	root := pythonProject(t, map[string]string{"bad.py": "def f(:\n"}, quietTools())
	res := runPython(t, root)
	fds := byRule(res.Findings, model.RuleParse)
	require.Len(t, fds, 1)
	assert.Contains(t, fds[0].Message, "cannot parse")
}

func runPython(t *testing.T, root string) *model.Result {
	t.Helper()
	cfg := config.Default()
	res, err := Run(context.Background(), cfg, Options{Root: root})
	require.NoError(t, err)
	return res
}

func byRule(fs []model.Finding, rule string) []model.Finding {
	var out []model.Finding
	for _, f := range fs {
		if f.Rule == rule {
			out = append(out, f)
		}
	}
	return out
}

func TestRunAppliesLimitsAndJoinsToolFindings(t *testing.T) {
	src := "def keep(x):\n" +
		"    # x = 1\n" +
		"    # y = 2\n" +
		"    if x:\n" +
		"        return 1\n" +
		"    else:\n" +
		"        return 2\n" +
		"\n" +
		"\n" +
		"@staticmethod\n" +
		"def busy():\n" +
		"    pass\n"
	ruff := `case " $* " in
  *" --select PLR2004 "*) echo "[]"; exit 0 ;;
esac
for a; do f=$a; done
printf '[{"code":"ERA001","filename":"%s","message":"Found commented-out code","location":{"row":2},"end_location":{"row":2}},' "$f"
printf '{"code":"ERA001","filename":"%s","message":"Found commented-out code","location":{"row":3},"end_location":{"row":3}},' "$f"
printf '{"code":"RET505","filename":"%s","message":"Unnecessary else after return statement","location":{"row":6},"end_location":{"row":6}},' "$f"
printf '{"code":"PT009","filename":"%s","message":"Use a regular assert","location":{"row":5},"end_location":{"row":5}}]' "$f"
`
	complexipy := `printf '[{"path":"%s","function_name":"busy","complexity":20,"line_start":10,"line_end":12}]' "$1"
`
	tools := quietTools()
	tools["ruff"], tools["complexipy"] = ruff, complexipy
	root := pythonProject(t, map[string]string{"app/m.py": src}, tools)
	res := runPython(t, root)

	cc := byRule(res.Findings, model.RuleCommentedCode)
	require.Len(t, cc, 1, "consecutive commented-out lines are one finding")
	assert.Equal(t, 2, cc[0].Value)
	assert.Equal(t, "keep", cc[0].Func)

	er := byRule(res.Findings, model.RuleEarlyReturn)
	require.Len(t, er, 1)
	assert.Equal(t, "keep", er[0].Func)

	assert.Empty(t, byRule(res.Findings, model.RuleTestAssert), "unittest assertions count only in test files")

	cog := byRule(res.Findings, model.RuleCognitive)
	require.Len(t, cog, 1)
	assert.Equal(t, "busy", cog[0].Func, "complexipy's decorator line maps to the function")
	assert.Equal(t, 11, cog[0].Line, "reported at the def line, like Go")
}

func TestProjectErrorsNameTheFix(t *testing.T) {
	root := pythonProject(t, map[string]string{"a.py": "x = 1\n"}, map[string]string{"complexipy": "echo '[]'\n", "jscpd": jscpdNone})
	pathDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(pathDir, "ruff"), []byte("#!/bin/sh\necho ran > "+filepath.Join(pathDir, "ran")+"\n"), 0o755))
	t.Setenv("PATH", pathDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	_, err := Run(context.Background(), config.Default(), Options{Root: root})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "uv add --dev ruff && uv sync")
	assert.NoFileExists(t, filepath.Join(pathDir, "ran"), "a ruff on PATH is never used")

	require.NoError(t, os.Remove(filepath.Join(root, "pyproject.toml")))
	_, err = Run(context.Background(), config.Default(), Options{Root: root})
	assert.ErrorContains(t, err, "python project .: no pyproject.toml")

	require.NoError(t, os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte("[project]\nname = \"x\"\n"), 0o644))
	_, err = Run(context.Background(), config.Default(), Options{Root: root})
	assert.ErrorContains(t, err, "project.requires-python not set")

	require.NoError(t, os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte("[project]\nrequires-python = \">=3.12\"\n"), 0o644))
	t.Setenv("UV_PROJECT_ENVIRONMENT", "elsewhere")
	_, err = Run(context.Background(), config.Default(), Options{Root: root})
	assert.ErrorContains(t, err, "no virtual environment")
}

func TestLowerBound(t *testing.T) {
	assert.Equal(t, "py312", lowerBound(">=3.12"))
	assert.Equal(t, "py311", lowerBound("<4, >=3.11.2"))
	assert.Equal(t, "py310", lowerBound("~=3.10"))
	assert.Equal(t, "", lowerBound("<4"))
}

func TestDiffRatchetFailsOnlyWorseFunctions(t *testing.T) {
	base := "def f(a, b, c):\n    return a\n\n\ndef g(a, b, c, d):\n    return a\n"
	root := pythonProject(t, map[string]string{"m.py": base}, quietTools())
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "add", "m.py", "pyproject.toml")
	git(t, root, "commit", "-q", "-m", "base")

	res, err := Run(context.Background(), config.Default(), Options{Root: root, DiffRef: "main"})
	require.NoError(t, err)
	assert.Empty(t, res.New, "old debt (g has 4 parameters) never fails")

	head := "def f(a, b, c, d, e):\n    return a\n\n\ndef g(a, b, c, d):\n    return a + 1\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "m.py"), []byte(head), 0o644))
	res, err = Run(context.Background(), config.Default(), Options{Root: root, DiffRef: "main"})
	require.NoError(t, err)
	require.Len(t, res.New, 1, "g changed but is no worse; f got worse")
	assert.Equal(t, "f", res.New[0].Func)
	assert.Equal(t, model.RuleSignature, res.New[0].Rule)
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func TestStepdown(t *testing.T) {
	src := "import functools\n\n\n" +
		"def helper():\n    return 1\n\n\n" +
		"def deco(f):\n    return f\n\n\n" +
		"@deco\n" +
		"def run():\n    return helper() + later()\n\n\n" +
		"def later():\n    return 2\n\n\n" +
		"def tool():\n    return 3\n\n\n" +
		"class Box:\n" +
		"    def size(self):\n        return 1\n\n" +
		"    def total(self):\n        return self.size() + tool() + self.extra()\n\n" +
		"    def extra(self):\n        return 2\n\n\n" +
		"def main():\n    run()\n\n\n" +
		"if __name__ == '__main__':\n    main()\n"
	root := pythonProject(t, map[string]string{"app/m.py": src}, quietTools())
	res := runPython(t, root)
	var got []string
	for _, f := range byRule(res.Findings, model.RuleStepdown) {
		got = append(got, f.Func)
	}
	// helper is above run; deco is used by module code before run ends; tool
	// is above the class whose method calls it; main runs last at the bottom.
	assert.ElementsMatch(t, []string{"helper", "tool", "Box.size", "run"}, got)
}

func TestReadability(t *testing.T) {
	src := "# ---- helpers ----\n" +
		"def ready(a, b, c):\n" +
		"    if a and b or c and a or b:\n" +
		"        return 1\n" +
		"    return 0  # end if\n\n\n" +
		"def pick(no_cache):\n" +
		"    if not no_cache:\n        return 1\n    else:\n        return 2\n\n\n" +
		"def other(x):\n" +
		"    if not x:\n        return 1\n    elif x > 0:\n        return 2\n    return 3\n\n\n" +
		"class Big:\n" +
		"    def a(self):\n        return 1\n\n" +
		"    def b(self):\n        return 2\n\n" +
		"    def c(self):\n        return 3\n"
	root := pythonProject(t, map[string]string{"app/m.py": src, "tests/test_m.py": "def test_long(a, b, c, d):\n    pass\n"}, quietTools())
	cfg, err := config.Parse(nil, "defaults")
	require.NoError(t, err)
	cfg.Python.Rules.TypeSize.MaxMethods = 2
	cfg.Python.Rules.FileSize.Lines = 20
	res, err := Run(context.Background(), cfg, Options{Root: root})
	signatures := 0
	require.NoError(t, err)
	var got []string
	for _, f := range res.Findings {
		switch f.Rule {
		case model.RuleCondition, model.RuleNegation, model.RuleNoiseComment, model.RuleTypeSize, model.RuleFileSize:
			got = append(got, fmt.Sprintf("%s:%d %s", f.Rule, f.Line, f.Func))
		case model.RuleSignature:
			signatures++
			assert.True(t, f.ReportOnly, "a test's signature does not fail the run yet")
		}
	}
	assert.ElementsMatch(t, []string{
		"noisecomment:1 ", "condition:3 ready", "noisecomment:5 ready",
		"negation:9 pick", "negation:9 pick", // the else, and not no_cache
		"typesize:23 Big", "filesize:1 ",
	}, got, "an if not with an elif is fine")
	assert.Equal(t, 1, signatures, "tests are checked")
}

func TestMagicStringsCombinesPythonPatternsAndRuff(t *testing.T) {
	src := `"""draft"""
DRAFT = "draft"

def show(state, other: "draft"):
    if state == "queued":
        return "draft"
    match state:
        case "draft" | "ready":
            return 'draft'
    return other
`
	tools := quietTools()
	tools["ruff"] = `case " $* " in
  *" --select PLR2004 "*)
    for f; do :; done
    printf '[{"code":"PLR2004","filename":"%s","message":"Magic value used in comparison","location":{"row":5},"end_location":{"row":5}}]' "$f"
    ;;
  *) echo "[]" ;;
esac
`
	root := pythonProject(t, map[string]string{"app/m.py": src, "app/test_states.py": src}, tools)
	cfg, err := config.Parse(nil, "test")
	require.NoError(t, err)
	res, err := Run(t.Context(), cfg, Options{Root: root})
	require.NoError(t, err)
	got := byRule(res.Findings, model.RuleMagicStrings)
	base.Sort(got)
	require.Len(t, got, 3)
	assert.Equal(t, 5, got[0].EndLine)
	assert.Contains(t, got[0].Message, "PLR2004")
	assert.Contains(t, got[1].Message, `"draft" occurs 3 times`)
	assert.Equal(t, 9, got[1].EndLine)
	assert.Contains(t, got[2].Message, `"draft", "ready"`)
}
