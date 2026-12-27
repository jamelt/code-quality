package java

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pkg/errors"

	"codequality/measured"
)

// rewritten prefixes the names of the methods that stand, in PMD's copies,
// for bodies it would not score.
const rewritten = "__cq"

// cpdMarkers would let a source hide its own duplicates from CPD, which has
// no option to ignore them.
var cpdMarkers = strings.NewReplacer("CPD-OFF", "cpd-off", "CPD-ON", "cpd-on", "CPD-START", "cpd-start", "CPD-END", "cpd-end")

// toolCopies are what PMD and CPD read, indexed by path. PMD reads the
// helper's presented text; CPD the source itself, which no stand-in alters.
type toolCopies struct {
	pmd, cpd *measured.Index
}

// writeCopies writes both under dir, one numbered directory per file and
// line numbers unchanged.
func writeCopies(dir string, files []measured.Source, measures map[string]*FileMeasure) (toolCopies, error) {
	var pmd, cpd []measured.Source
	for i, f := range files {
		data, err := os.ReadFile(f.Abs)
		if err != nil {
			return toolCopies{}, errors.Wrap(err, "copy "+f.Rel)
		}
		at := filepath.Join(strconv.Itoa(i), filepath.Base(f.Abs))
		source := measured.Source{Rel: f.Rel, Abs: filepath.Join(dir, "cpd", at), Test: f.Test}
		if err := writeCopy(source.Abs, strings.ToValidUTF8(string(data), "\uFFFD")); err != nil {
			return toolCopies{}, errors.Wrap(err, "copy "+f.Rel)
		}
		cpd = append(cpd, source)
		source.Abs = filepath.Join(dir, "pmd", at)
		if err := writeCopy(source.Abs, measures[f.Rel].Presented); err != nil {
			return toolCopies{}, errors.Wrap(err, "copy "+f.Rel)
		}
		pmd = append(pmd, source)
	}
	return toolCopies{pmd: measured.NewIndex(pmd), cpd: measured.NewIndex(cpd)}, nil
}

func writeCopy(abs, text string) error {
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return err
	}
	return os.WriteFile(abs, []byte(cpdMarkers.Replace(text)), 0o600)
}
