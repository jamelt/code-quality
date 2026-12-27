package report

import (
	"fmt"
	"io"
	"strings"
)

// Markdown writes the report as Markdown tables.
func Markdown(w io.Writer, v View) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Code quality report\n\n%s\n\nBy rule: %s\n", strings.ReplaceAll(v.Headline, "\n", "  \n"), v.ByRule)
	if len(v.Listed) > 0 {
		mdPackages(&b, v)
		for _, t := range v.Tables {
			mdTable(&b, t, v.Top)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func mdPackages(b *strings.Builder, v View) {
	fmt.Fprintf(b, "\n## Top packages (%d with findings)\n\n", len(v.Packages))
	fmt.Fprintf(b, "| Package | Debt | Grade | Funcs | Findings | %s | other |\n", strings.Join(v.Columns, " | "))
	fmt.Fprintf(b, "|---|--:|:-:|--:|--:|%s--:|\n", strings.Repeat("--:|", len(v.Columns)))
	for i, p := range v.Packages {
		if i == v.Top {
			break
		}
		cells := strings.ReplaceAll(ruleCells(p, v.Columns), "\t", " | ")
		fmt.Fprintf(b, "| `%s` | %s | %s | %d | %d | %s | %d |\n",
			p.Package, Duration(p.Debt), orDash(p.Grade), p.Functions, p.Findings, cells, other(p, v.Columns))
	}
}

func mdTable(b *strings.Builder, t Table, top int) {
	fmt.Fprintf(b, "\n## %s (%d%s)%s\n\n| Value | Function | Where | Detail |\n|--:|---|---|---|\n",
		t.Title, len(t.Rows), shown(len(t.Rows), top), reportOnlyNote(t))
	for i, f := range t.Rows {
		if i == top {
			break
		}
		fmt.Fprintf(b, "| %d | `%s` | `%s` | %s |\n", f.Value, orDash(f.Func), f.Pos(), escape(f.Message))
	}
}

func escape(s string) string {
	return strings.ReplaceAll(s, "|", `\|`)
}
