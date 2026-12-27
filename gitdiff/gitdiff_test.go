package gitdiff

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// repo is a throwaway git repository.
type repo struct {
	t   *testing.T
	dir string
}

// repo

func (r *repo) write(rel, body string) {
	r.t.Helper()
	p := filepath.Join(r.dir, rel)
	require.NoError(r.t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(r.t, os.WriteFile(p, []byte(body), 0o644))
}

func (r *repo) commit(msg string) {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", msg)
}

func (r *repo) git(args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Dir = r.dir
	out, err := cmd.CombinedOutput()
	require.NoError(r.t, err, string(out))
}

func TestOpenFindsAddedLines(t *testing.T) {
	r := newRepo(t)
	r.write("a.go", "package a\n\nfunc A() {}\n")
	r.write("gone.go", "package a\n")
	r.commit("base")
	r.git("branch", "base")
	r.write("a.go", "package a\n\nfunc A() {}\n\nfunc B() {}\n")
	r.write("b.go", "package a\n")
	require.NoError(t, os.Remove(filepath.Join(r.dir, "gone.go")))
	r.commit("change")
	r.write("c.go", "package a\n") // untracked

	d, err := Open(r.dir, "base", "*.go")
	require.NoError(t, err)
	assert.False(t, d.Touches("a.go", 1, 3))
	assert.True(t, d.Touches("a.go", 4, 5))
	assert.True(t, d.Touches("b.go", 1, 1), "new committed file")
	assert.True(t, d.Touches("c.go", 1, 1), "untracked file")
	assert.False(t, d.Touches("gone.go", 1, 1))
	assert.Equal(t, []string{"a.go"}, d.Files(), "only files that existed at the base")

	data, err := d.BaseContent("a.go")
	require.NoError(t, err)
	assert.Equal(t, "package a\n\nfunc A() {}", string(data))

	assert.True(t, d.BaseExists("a.go"))
	assert.True(t, d.BaseExists("gone.go"), "deleted at head, still at the base")
	assert.False(t, d.BaseExists("b.go"), "new committed file")
	assert.False(t, d.BaseExists("c.go"), "untracked file")
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	r := &repo{t: t, dir: dir}
	r.git("init", "-q", "-b", "main")
	return r
}

func TestOpenUsesTheMergeBase(t *testing.T) {
	r := newRepo(t)
	r.write("a.go", "package a\n")
	r.commit("base")
	r.git("checkout", "-q", "-b", "feature")
	r.write("f.go", "package a\n")
	r.commit("feature")
	r.git("checkout", "-q", "main")
	r.write("m.go", "package a\n")
	r.commit("main moves on")
	r.git("checkout", "-q", "feature")

	d, err := Open(r.dir, "main", "*.go")
	require.NoError(t, err)
	assert.True(t, d.Touches("f.go", 1, 1))
	assert.False(t, d.Touches("m.go", 1, 1), "main's own changes are not the branch's")
}

func TestOpenRejectsUnknownRef(t *testing.T) {
	r := newRepo(t)
	r.write("a.go", "package a\n")
	r.commit("base")
	_, err := Open(r.dir, "nope", "*.go")
	assert.ErrorContains(t, err, "merge base of nope")
}

func TestOpenOnlySeesItsPathspecs(t *testing.T) {
	r := newRepo(t)
	r.write("a.go", "package a\n")
	r.commit("base")
	r.git("branch", "base")
	r.write("a.go", "package a\n\nvar X = 1\n")
	r.write("web/app.ts", "export const x = 1\n")

	d, err := Open(r.dir, "base", "*.ts")
	require.NoError(t, err)
	assert.True(t, d.Touches("web/app.ts", 1, 1))
	assert.False(t, d.Touches("a.go", 3, 3), "Go changes are outside *.ts")
}

func TestOpenPreservesPatchAndUntrackedPaths(t *testing.T) {
	r := newRepo(t)
	r.write("crate with space/lib.rs", "fn before() {}\n")
	r.write("crate-λ/lib.rs", "fn before() {}\n")
	r.commit("base")
	r.write("crate with space/lib.rs", "fn after() {}\n")
	r.write("crate-λ/lib.rs", "fn after() {}\n")
	r.write("untracked λ.rs", "fn fresh() {}\n")
	d, err := Open(r.dir, "main", "*.rs")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"crate with space/lib.rs", "crate-λ/lib.rs"}, d.Files())
	for _, file := range []string{"crate with space/lib.rs", "crate-λ/lib.rs", "untracked λ.rs"} {
		assert.True(t, d.Touches(file, 1, 1), file)
	}
}
