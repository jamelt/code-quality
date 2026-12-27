package web

import (
	"regexp"
	"strings"
)

var (
	blockOpen = regexp.MustCompile(`^<(template|script|style)(\s[^>]*)?>`)
	langAttr  = regexp.MustCompile(`\blang=["']([\w-]+)["']`)
)

// block is one top-level block of a single-file component.
type block struct {
	Name  string // template, script or style
	Lang  string // "" when the block has no lang attribute
	Attrs string
	// Line is the first content line (1-based); Body holds the content lines.
	Line int
	Body []string
}

// templateBlock returns the component's template block, if it has one.
func templateBlock(src string) (block, bool) {
	for _, b := range blocks(src) {
		if b.Name == "template" {
			return b, true
		}
	}
	return block{}, false
}

// blocks splits an SFC into its top-level blocks. Top-level tags start at
// column 0, the convention every formatter keeps, which is what tells them
// apart from nested <template> tags in HTML templates.
func blocks(src string) []block {
	lines := strings.Split(src, "\n")
	var out []block
	for i := 0; i < len(lines); i++ {
		m := blockOpen.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		b := block{Name: m[1], Attrs: m[2], Line: i + 2}
		if l := langAttr.FindStringSubmatch(m[2]); l != nil {
			b.Lang = l[1]
		}
		end := closing(lines, i+1, m[1])
		b.Body = lines[i+1 : end]
		out = append(out, b)
		i = end
	}
	return out
}

func closing(lines []string, from int, name string) int {
	for j := from; j < len(lines); j++ {
		if strings.HasPrefix(lines[j], "</"+name+">") {
			return j
		}
	}
	return len(lines)
}
