package java

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pkg/errors"

	"codequality/measured"
)

// helperSources is the measuring helper, compiled with the machine's JDK.
//
//go:embed helper/*.java
var helperSources embed.FS

const helperMain = "Measure"

// FileMeasure is one file's measures: the shared ones, and Java's own.
type FileMeasure struct {
	measured.Facts
	Generated bool      `json:"generated"`
	Hits      []Hit     `json:"hits"`
	Rewrites  []Rewrite `json:"rewrites"`
	// Presented is the copy PMD reads: the source with each rewrite shown as
	// a method, on the same lines.
	Presented string `json:"presented"`
}

// Hit is one place a syntactic rule matched.
type Hit struct {
	Rule   string `json:"rule"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
	Func   string `json:"func"`
	Line   int    `json:"line"`
	End    int    `json:"end"`
}

// Rewrite is a body PMD scores only when the copy presents it as a method:
// an initializer, a compact constructor or a field's block lambda.
type Rewrite struct {
	Kind   string `json:"kind"` // static, instance, compact or lambda
	Func   string `json:"func"`
	Line   int    `json:"line"`
	Column int    `json:"column"` // in the source: of its brace, name or start
}

// Measure runs the helper over files; release is the Java language level,
// or 0 for the JDK's own.
func (j JDK) Measure(ctx context.Context, release int, files []measured.Source) ([]FileMeasure, error) {
	classes, done, err := j.compileHelper(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	var input strings.Builder
	for _, f := range files {
		if strings.ContainsAny(f.Rel+f.Abs, "\t\n") {
			return nil, errors.Errorf("a tab or newline in the file name %q", f.Rel)
		}
		input.WriteString(f.Rel + "\t" + f.Abs + "\n")
	}
	args := []string{"-cp", classes, helperMain}
	if release > 0 {
		args = append(args, "--release", strconv.Itoa(release))
	}
	cmd := exec.CommandContext(ctx, j.Java, args...)
	cmd.Dir = classes
	cmd.Stdin = strings.NewReader(input.String())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.Wrapf(err, "java helper: %s", strings.TrimSpace(stderr.String()))
	}
	return j.decode(out)
}

func (j JDK) decode(out []byte) ([]FileMeasure, error) {
	var m struct {
		Files []FileMeasure `json:"files"`
	}
	if err := json.Unmarshal(out, &m); err != nil {
		return nil, errors.Wrap(err, "read java helper output")
	}
	for i := range m.Files {
		if e := m.Files[i].Error; e != nil {
			e.Msg = fmt.Sprintf("JDK %d cannot parse this file: %s", j.Version, e.Msg)
		}
	}
	return m.Files, nil
}

// compileHelper returns the directory of the helper's classes and what to do
// when done with it. They live in the user's own cache, compiled when the
// sources or the JDK are new; without one they are compiled into a private
// directory for this run, since another user could write to a shared one.
func (j JDK) compileHelper(ctx context.Context) (string, func(), error) {
	names, key, err := helperKey(j.Version)
	if err != nil {
		return "", nil, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return j.privateHelper(ctx, names)
	}
	parent := filepath.Join(cache, "code-quality", "java-helper")
	dir := filepath.Join(parent, key)
	keep := func() {}
	if _, err := os.Stat(filepath.Join(dir, helperMain+".class")); err == nil {
		return dir, keep, nil
	}
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", nil, errors.Wrap(err, "java helper cache")
	}
	tmp, err := os.MkdirTemp(parent, "build-")
	if err != nil {
		return "", nil, errors.Wrap(err, "java helper cache")
	}
	defer os.RemoveAll(tmp)
	if err := j.build(ctx, tmp, names); err != nil {
		return "", nil, err
	}
	if err := os.Rename(tmp, dir); err != nil {
		if _, statErr := os.Stat(filepath.Join(dir, helperMain+".class")); statErr != nil {
			return "", nil, errors.Wrap(err, "java helper cache")
		}
	}
	return dir, keep, nil
}

func (j JDK) privateHelper(ctx context.Context, names []string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "codequality-java-helper-")
	if err != nil {
		return "", nil, errors.Wrap(err, "java helper directory")
	}
	remove := func() { os.RemoveAll(dir) }
	if err := j.build(ctx, dir, names); err != nil {
		remove()
		return "", nil, err
	}
	return dir, remove, nil
}

// helperKey is the helper's source names and the cache key of the sources
// and the JDK's version.
func helperKey(version int) ([]string, string, error) {
	names, err := fs.Glob(helperSources, "helper/*.java")
	if err != nil {
		return nil, "", errors.Wrap(err, "java helper sources")
	}
	sum := sha256.New()
	fmt.Fprintln(sum, version)
	for _, name := range names {
		data, err := helperSources.ReadFile(name)
		if err != nil {
			return nil, "", errors.Wrap(err, "java helper sources")
		}
		fmt.Fprintln(sum, name, len(data))
		sum.Write(data)
	}
	return names, hex.EncodeToString(sum.Sum(nil))[:16], nil
}

// build writes the sources to dir and compiles them there.
func (j JDK) build(ctx context.Context, dir string, names []string) error {
	args := []string{"--release", strconv.Itoa(minJDK), "-encoding", "UTF-8", "-proc:none", "-cp", dir, "-d", dir}
	for _, name := range names {
		data, err := helperSources.ReadFile(name)
		if err != nil {
			return errors.Wrap(err, "java helper sources")
		}
		path := filepath.Join(dir, filepath.Base(name))
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return errors.Wrap(err, "write java helper")
		}
		args = append(args, path)
	}
	cmd := exec.CommandContext(ctx, j.Javac, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return errors.Wrapf(err, "compile java helper: %s", strings.TrimSpace(string(out)))
}
