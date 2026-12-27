package shell

import (
	"bytes"
	"fmt"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"codequality/config"
)

// formatter checks scripts against shfmt's printer with the configured flags,
// in-process, so no shfmt binary is needed to check; shfmt with Flags fixes.
type formatter struct {
	printer *syntax.Printer
	Flags   string
}

func newFormatter(f config.ShellFmt) *formatter {
	opts := []syntax.PrinterOption{
		syntax.Indent(uint(f.Indent)), syntax.BinaryNextLine(f.BinaryNext),
		syntax.SwitchCaseIndent(f.CaseIndent), syntax.SpaceRedirects(f.SpaceRedirs),
		syntax.FunctionNextLine(f.FuncNextLine),
	}
	flags := []string{fmt.Sprintf("-i %d", f.Indent)}
	for _, o := range []struct {
		on   bool
		flag string
	}{{f.BinaryNext, "-bn"}, {f.CaseIndent, "-ci"}, {f.SpaceRedirs, "-sr"}, {f.FuncNextLine, "-fn"}} {
		if o.on {
			flags = append(flags, o.flag)
		}
	}
	return &formatter{printer: syntax.NewPrinter(opts...), Flags: strings.Join(flags, " ")}
}

// changed returns how many lines differ from shfmt's output, 0 if none.
func (f *formatter) changed(s *Script) int {
	var buf bytes.Buffer
	if err := f.printer.Print(&buf, s.AST); err != nil || bytes.Equal(buf.Bytes(), s.Src) {
		return 0
	}
	return lineDiff(s.Src, buf.Bytes())
}

// lineDiff counts lines in a that b lacks, as a multiset: a cheap stand-in
// for a diff that is exact when formatting only changes lines in place.
func lineDiff(a, b []byte) int {
	have := map[string]int{}
	for line := range bytes.Lines(b) {
		have[string(bytes.TrimRight(line, "\n"))]++
	}
	n := 0
	for line := range bytes.Lines(a) {
		key := string(bytes.TrimRight(line, "\n"))
		if have[key] > 0 {
			have[key]--
			continue
		}
		n++
	}
	return max(n, 1)
}
