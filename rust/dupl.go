package rust

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/pkg/errors"

	"codequality/base"
	"codequality/config"
	"codequality/jscpd"
	"codequality/measured"
	"codequality/model"
)

func (c *checker) duplicates(ctx context.Context, root string, inputs []input) ([]model.Finding, error) {
	rule := &c.cfg.Rust.Rules.Dupl
	var files []*input
	for i := range inputs {
		file := &inputs[i]
		if !c.skip(file) && file.facts.Error == nil && c.cfg.Rust.Applies(rule, file.Rel, file.Test) {
			files = append(files, file)
		}
	}
	if len(files) == 0 {
		return nil, nil
	}
	bin := jscpd.Executable()
	if bin == "" {
		return nil, errors.New("Rust duplication needs jscpd 5: run make tools in the code-quality checkout")
	}
	bin, err := base.ExternalExecutable(root, bin)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "codequality-rustdupl-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	run := cloneRun{dir: dir, files: map[string]*input{}}
	maxSize, err := run.writeCopies(files, rule)
	if err != nil {
		return nil, err
	}
	detect := jscpd.Runner{Bin: bin, Format: "rust", MinTokens: rule.Threshold}
	clones, err := detect.RunContext(ctx, dir, "--mode", "weak", "--kind", "exact",
		"--min-lines", "1", "--max-size", strconv.Itoa(maxSize+1)+"b", "--no-gitignore")
	if err != nil {
		return nil, errors.Wrap(err, "Rust duplication (requires jscpd 5 from make tools)")
	}
	return run.findings(clones, rule.ReportOnlyTests)
}

type cloneRun struct {
	dir   string
	files map[string]*input
}

func (r cloneRun) writeCopies(files []*input, rule *config.Rule) (int, error) {
	replacement, err := unusedMarker(files)
	if err != nil {
		return 0, err
	}
	maxSize := 0
	for i, file := range files {
		name := fmt.Sprintf("%d.rs", i)
		var skipped []span
		if !rule.Tests {
			skipped = file.facts.Tests
		}
		if err := os.WriteFile(filepath.Join(r.dir, name), cloneSource(file.body, replacement, skipped), 0o600); err != nil {
			return 0, errors.Wrapf(err, "copy %s for Rust duplication", file.Rel)
		}
		r.files[name] = file
		maxSize = max(maxSize, len(file.body))
	}
	return maxSize, nil
}

const ignoreMarker = "jscpd:ignore-"

// jscpd scans for markers in raw source, even inside a string. A marker of
// the same length that is absent from all inputs preserves offsets and keeps
// distinct literal values distinct in the detector.
func unusedMarker(files []*input) ([]byte, error) {
	const candidates = 36 * 36 * 36 * 36
	for i := range candidates {
		prefix := strconv.FormatInt(int64(i), 36)
		candidate := []byte("z" + "0000"[len(prefix):] + prefix + ":ignore-")
		if !slices.ContainsFunc(files, func(file *input) bool { return bytes.Contains(file.body, candidate) }) {
			return candidate, nil
		}
	}
	return nil, errors.New("could not reserve a Rust duplication marker")
}

func cloneSource(source, replacement []byte, skipped []span) []byte {
	body := bytes.ReplaceAll(source, []byte(ignoreMarker), replacement)
	for _, area := range skipped {
		for i := area.From; i < area.To; i++ {
			if body[i] != '\r' && body[i] != '\n' {
				body[i] = ' '
			}
		}
	}
	return body
}

type occurrence struct {
	file *input
	site jscpd.CloneFile
}

func (r cloneRun) site(site jscpd.CloneFile) (occurrence, error) {
	file := r.files[site.Name]
	if file == nil || site.Start <= 0 || site.End < site.Start || site.End > file.facts.Lines ||
		site.StartLoc.Position < 0 || site.EndLoc.Position <= site.StartLoc.Position || site.EndLoc.Position > len(file.body) {
		return occurrence{}, errors.Errorf("invalid Rust clone occurrence from jscpd in %q", site.Name)
	}
	return occurrence{file, site}, nil
}

func (r cloneRun) findings(clones []jscpd.Clone, reportOnlyTests bool) ([]model.Finding, error) {
	pairs := map[occurrence]occurrence{}
	for _, clone := range clones {
		first, err := r.site(clone.FirstFile)
		if err != nil {
			return nil, err
		}
		second, err := r.site(clone.SecondFile)
		if err != nil {
			return nil, err
		}
		link(pairs, first, second)
		link(pairs, second, first)
	}
	sites := make([]occurrence, 0, len(pairs))
	for site := range pairs {
		sites = append(sites, site)
	}
	slices.SortFunc(sites, compareSite)
	findings := make([]model.Finding, 0, len(sites))
	for _, here := range sites {
		there := pairs[here]
		start, end := here.site.Start, here.site.End
		finding := model.Finding{Rule: model.RuleDuplicate, File: here.file.Rel, Func: here.file.funcAt(start, end),
			Line: start, EndLine: end, Value: end - start + 1,
			Message:    fmt.Sprintf("lines %d-%d duplicate %s:%d-%d", start, end, there.file.Rel, there.site.Start, there.site.End),
			ReportOnly: reportOnlyTests && here.isTest()}
		findings = append(findings, measured.Finding(finding))
	}
	return findings, nil
}

func link(pairs map[occurrence]occurrence, here, there occurrence) {
	other, exists := pairs[here]
	if !exists || compareSite(there, other) < 0 {
		pairs[here] = there
	}
}

func compareSite(a, b occurrence) int {
	return cmp.Or(cmp.Compare(a.file.Rel, b.file.Rel),
		cmp.Compare(a.site.StartLoc.Position, b.site.StartLoc.Position),
		cmp.Compare(a.site.EndLoc.Position, b.site.EndLoc.Position))
}

func (site occurrence) isTest() bool {
	return site.file.Test || slices.ContainsFunc(site.file.facts.Tests, func(area span) bool {
		return site.site.StartLoc.Position >= area.From && site.site.EndLoc.Position <= area.To
	})
}
