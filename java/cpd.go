package java

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/pkg/errors"

	"codequality/measured"
	"codequality/model"
)

// cloneSite is one occurrence of a duplicated block.
type cloneSite struct {
	Path string `xml:"path,attr"`
	Line int    `xml:"line,attr"`
	End  int    `xml:"endline,attr"`
}

// parseCPD reads CPD's XML report as the occurrences of each duplication.
func parseCPD(data []byte) ([][]cloneSite, error) {
	var report struct {
		Duplications []struct {
			Files []cloneSite `xml:"file"`
		} `xml:"duplication"`
	}
	if err := xml.Unmarshal(data, &report); err != nil {
		return nil, errors.Wrap(err, "read CPD report")
	}
	out := make([][]cloneSite, len(report.Duplications))
	for i, d := range report.Duplications {
		out[i] = d.Files
	}
	return out, nil
}

// dupFindings runs PMD's CPD over the copies the dupl rule covers. Every
// occurrence is a finding pointing at the next, as Go's dupl rule reports.
func (t *toolRun) dupFindings() ([]model.Finding, error) {
	r := &t.cfg.Java.Rules.Dupl
	files := t.copies.cpd.Paths(func(f *measured.Source) bool { return t.cfg.Java.Applies(r, f.Rel) })
	if len(files) == 0 {
		return nil, nil
	}
	report := filepath.Join(t.dir, "cpd.xml")
	args := []string{"cpd", "--minimum-tokens", strconv.Itoa(r.Threshold), "-l", "java", "-f", "xml",
		"--no-fail-on-violation", "-r", report}
	if err := t.tool("cpd", files, args); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(report)
	if err != nil {
		return nil, errors.Wrap(err, "read CPD report")
	}
	clones, err := parseCPD(data)
	if err != nil {
		return nil, err
	}
	var out []model.Finding
	for _, sites := range clones {
		for i, site := range sites {
			fd, err := t.cloneFinding(site, sites[(i+1)%len(sites)])
			if err != nil {
				return nil, err
			}
			out = append(out, fd)
		}
	}
	return out, nil
}

// cloneFinding says the block at site repeats the one at next.
func (t *toolRun) cloneFinding(site, next cloneSite) (model.Finding, error) {
	here, there := t.copies.cpd.Lookup(t.dir, site.Path), t.copies.cpd.Lookup(t.dir, next.Path)
	if here == nil || there == nil {
		return model.Finding{}, errors.Errorf("CPD reported a file it was not given: %s", site.Path)
	}
	fd := measured.Finding(model.Finding{Rule: model.RuleDuplicate, File: here.Rel, Line: site.Line, EndLine: site.End,
		Value:   site.End - site.Line + 1,
		Message: fmt.Sprintf("lines %d-%d duplicate %s:%d-%d", site.Line, site.End, there.Rel, next.Line, next.End)})
	// a clone can start above its function
	if fn := t.byFile[here.Rel].FuncAt(site.Line); fn != nil && site.End <= fn.End {
		fd.Func = fn.Qualname
	}
	return fd, nil
}
