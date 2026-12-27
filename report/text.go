package report

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

// Text writes the human report.
func Text(w io.Writer, v View) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "codequality: %s\nby rule: %s\n", v.Headline, v.ByRule)
	if len(v.Listed) > 0 {
		textPackages(tw, v)
		for _, t := range v.Tables {
			textTable(tw, t, v.Top)
		}
	}
	return tw.Flush()
}

func textPackages(w io.Writer, v View) {
	fmt.Fprintf(w, "\nTop packages (%d with findings)\n", len(v.Packages))
	fmt.Fprintf(w, "  debt\tgrade\tfuncs\tfindings\t%s\tother\tpackage\n", strings.Join(v.Columns, "\t"))
	for i, p := range v.Packages {
		if i == v.Top {
			break
		}
		fmt.Fprintf(w, "  %s\t%s\t%d\t%d\t%s\t%d\t%s\n",
			Duration(p.Debt), orDash(p.Grade), p.Functions, p.Findings, ruleCells(p, v.Columns), other(p, v.Columns), p.Package)
	}
}

func textTable(w io.Writer, t Table, top int) {
	fmt.Fprintf(w, "\n%s (%d%s)%s\n", t.Title, len(t.Rows), shown(len(t.Rows), top), reportOnlyNote(t))
	for i, f := range t.Rows {
		if i == top {
			break
		}
		fmt.Fprintf(w, "  %d\t%s\t%s\t%s\n", f.Value, orDash(f.Func), f.Pos(), f.Message)
	}
}

func ruleCells(p PackageRow, cols []string) string {
	cells := make([]string, len(cols))
	for i, r := range cols {
		cells[i] = fmt.Sprint(p.ByRule[r])
	}
	return strings.Join(cells, "\t")
}

func other(p PackageRow, cols []string) int {
	n := p.Findings
	for _, r := range cols {
		n -= p.ByRule[r]
	}
	return n
}

func shown(n, top int) string {
	if n > top {
		return fmt.Sprintf(", top %d", top)
	}
	return ""
}

func reportOnlyNote(t Table) string {
	if t.ReportOnly {
		return " [report only]"
	}
	return ""
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
