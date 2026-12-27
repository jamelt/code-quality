// Package gitdiff tells the ratchet which lines a change added, compared with
// the merge base of a git ref, and reads files as they were at that base.
package gitdiff

import (
	"bufio"
	"bytes"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/pkg/errors"
)

var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

// Diff is the working tree compared with a base commit.
type Diff struct {
	Root  string // repository top level
	Base  string // merge-base commit
	added map[string]map[int]bool
	fresh map[string]bool // files absent at the base: every line is added
	// moved maps each working-tree path to the base path git's rename and
	// copy detection (-M -C, default similarity) reports for it.
	moved map[string]string
}

// Toplevel returns the repository root holding dir.
func Toplevel(dir string) (string, error) {
	return git(dir, "rev-parse", "--show-toplevel")
}

// Open diffs the files matching pathspecs (git pathspecs such as "*.go") in
// the working tree, committed or not, plus untracked ones, against the merge
// base of ref and HEAD.
func Open(root, ref string, pathspecs ...string) (*Diff, error) {
	base, err := git(root, "merge-base", ref, "HEAD")
	if err != nil {
		return nil, errors.Wrapf(err, "find merge base of %s", ref)
	}
	d := &Diff{Root: root, Base: base, added: map[string]map[int]bool{}, fresh: map[string]bool{}}
	diffArgs := []string{"diff", "-U0", "--no-color", "--no-renames", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/", base, "--"}
	out, err := git(root, append(diffArgs, pathspecs...)...)
	if err != nil {
		return nil, err
	}
	if err := d.parse(out); err != nil {
		return nil, err
	}
	if err := d.moves(pathspecs); err != nil {
		return nil, err
	}
	return d, d.addUntracked(pathspecs)
}

// Diff

// Touches reports whether any line in [from, to] of the file was added.
func (d *Diff) Touches(rel string, from, to int) bool {
	if d.fresh[rel] {
		return true
	}
	lines := d.added[rel]
	for l := from; l <= to && lines != nil; l++ {
		if lines[l] {
			return true
		}
	}
	return false
}

// Files lists the changed files that existed at the base.
func (d *Diff) Files() []string {
	var out []string
	for f := range d.added {
		if !d.fresh[f] {
			out = append(out, f)
		}
	}
	return out
}

// BaseExists reports whether the file existed at the base.
func (d *Diff) BaseExists(rel string) bool {
	_, err := git(d.Root, "cat-file", "-e", d.Base+":"+rel)
	return err == nil
}

// BaseContent is the file as it was at the base.
func (d *Diff) BaseContent(rel string) ([]byte, error) {
	out, err := git(d.Root, "show", d.Base+":"+rel)
	return []byte(out), err
}

// BaseRel maps a working-tree path to the path the file had at the base:
// the old name when git detected a rename or copy of it, the path itself
// otherwise.
func (d *Diff) BaseRel(rel string) string {
	if old, ok := d.moved[rel]; ok {
		return old
	}
	return rel
}

// Moved lists the working-tree paths of the files git detected as renames or
// copies from the base, so a moved file keeps its base findings.
func (d *Diff) Moved() []string {
	var out []string
	for rel := range d.moved {
		out = append(out, rel)
	}
	sort.Strings(out)
	return out
}

func (d *Diff) parse(out string) error {
	var file, old string
	var haveHeader bool
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "diff --git "):
			file, old, haveHeader = "", "", false
		case !haveHeader && strings.HasPrefix(line, "--- "):
			old = strings.TrimPrefix(line, "--- ")
		case !haveHeader && old != "" && strings.HasPrefix(line, "+++ "):
			var err error
			file, err = patchPath(strings.TrimPrefix(line, "+++ "))
			if err != nil {
				return err
			}
			haveHeader = true
			if old == "/dev/null" && file != "" {
				d.fresh[file] = true
			}
		case file != "" && strings.HasPrefix(line, "@@"):
			d.addHunk(file, line)
		}
	}
	return errors.Wrap(sc.Err(), "read diff")
}

// patchPath decodes Git's pathname quoting and the tab used after an
// unquoted path with spaces. /dev/null indicates a deletion.
func patchPath(header string) (string, error) {
	name := strings.TrimSuffix(header, "\t")
	if strings.HasPrefix(name, `"`) {
		var err error
		name, err = strconv.Unquote(name)
		if err != nil {
			return "", errors.Wrap(err, "decode git diff path")
		}
	}
	if name == "/dev/null" {
		return "", nil
	}
	rel, ok := strings.CutPrefix(name, "b/")
	if !ok {
		return "", errors.Errorf("unexpected git diff path %q", name)
	}
	return rel, nil
}

func (d *Diff) addHunk(file, header string) {
	m := hunkHeader.FindStringSubmatch(header)
	if m == nil {
		return
	}
	start, _ := strconv.Atoi(m[1])
	count := 1
	if m[2] != "" {
		count, _ = strconv.Atoi(m[2])
	}
	if d.added[file] == nil {
		d.added[file] = map[int]bool{}
	}
	for i := range count {
		d.added[file][start+i] = true
	}
}

func (d *Diff) addUntracked(pathspecs []string) error {
	out, err := git(d.Root, append([]string{"ls-files", "-z", "--others", "--exclude-standard", "--"}, pathspecs...)...)
	if err != nil {
		return err
	}
	for _, f := range strings.Split(out, "\x00") {
		if f != "" {
			d.fresh[f] = true
		}
	}
	return nil
}

// moves records, for each working-tree path, the base path it is a rename
// of or a copy from (git diff -M -C, default similarity).
func (d *Diff) moves(pathspecs []string) error {
	d.moved = map[string]string{}
	out, err := git(d.Root, append([]string{"diff", "-M", "-C", "--name-status", "-z", d.Base, "--"}, pathspecs...)...)
	if err != nil {
		return err
	}
	// -z separates the fields with NUL: status and path, and for a rename
	// or copy status, old path and new path.
	fields := strings.Split(out, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		status, old := fields[i], fields[i+1]
		if !strings.HasPrefix(status, "R") && !strings.HasPrefix(status, "C") {
			continue
		}
		if i+2 >= len(fields) {
			return errors.Errorf("git reported the move of %s without a new path", old)
		}
		d.moved[fields[i+2]] = old
		i++
	}
	return nil
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", errors.Wrapf(err, "git %s: %s", strings.Join(args, " "), strings.TrimSpace(stderr.String()))
	}
	return strings.TrimRight(string(out), "\n"), nil
}
