package web

import (
	"regexp"
	"sort"
	"strings"
)

var (
	pugTag      = regexp.MustCompile(`^([\w:#.+-]*)(\(.*?\))?`)
	pugAttrName = regexp.MustCompile(`([:@#]?[\w.:-]+)\s*(=|\s|,|\))`)
	pugQuoted   = regexp.MustCompile(`"[^"]*"|'[^']*'|` + "`[^`]*`")
	pugKeywords = map[string]bool{"if": true, "else": true, "each": true, "for": true, "while": true, "case": true, "when": true, "default": true, "unless": true, "block": true, "include": true}
)

// node is one Pug line with the lines nested under it.
type node struct {
	Line     int // 1-based line in the component
	Indent   int
	Norm     string // the line's structure: tag, classes and attribute names
	Children []*node
	size     int // lines in the subtree
	end      int // last line of the subtree
	sig      string
}

// parsePug builds the indentation tree of a Pug template. Blank lines and
// comments are left out; text blocks (a line ending in ".") count as one
// line with their text.
func parsePug(b block) []*node {
	root := &node{Indent: -1}
	stack := []*node{root}
	skipUnder := -1 // indent of a comment or text block whose body is skipped
	for i, raw := range b.Body {
		text := strings.TrimSpace(raw)
		indent := len(raw) - len(strings.TrimLeft(raw, " \t"))
		if text == "" || (skipUnder >= 0 && indent > skipUnder) {
			continue
		}
		skipUnder = -1
		if strings.HasPrefix(text, "//") {
			skipUnder = indent
			continue
		}
		for len(stack) > 1 && stack[len(stack)-1].Indent >= indent {
			stack = stack[:len(stack)-1]
		}
		n := &node{Line: b.Line + i, Indent: indent, Norm: normalize(text)}
		parent := stack[len(stack)-1]
		parent.Children = append(parent.Children, n)
		stack = append(stack, n)
		if strings.HasSuffix(text, ".") && !strings.Contains(text, " ") {
			skipUnder = indent
		}
	}
	measure(root)
	return root.Children
}

// normalize keeps a line's structure and drops what varies between copies:
// text, attribute values and expressions.
func normalize(text string) string {
	if strings.HasPrefix(text, "|") {
		return "|"
	}
	word := strings.Fields(text)[0]
	if pugKeywords[word] {
		return word
	}
	m := pugTag.FindStringSubmatch(pugQuoted.ReplaceAllString(text, `""`))
	if m == nil || m[0] == "" {
		return "text"
	}
	var names []string
	for _, a := range pugAttrName.FindAllStringSubmatch(m[2], -1) {
		names = append(names, a[1])
	}
	sort.Strings(names)
	return m[1] + "(" + strings.Join(names, " ") + ")"
}

// measure fills in each subtree's size, last line and signature.
func measure(n *node) {
	n.size, n.end = 1, n.Line
	parts := []string{n.Norm}
	for _, c := range n.Children {
		measure(c)
		n.size += c.size
		n.end = max(n.end, c.end)
		parts = append(parts, c.sig)
	}
	n.sig = "{" + strings.Join(parts, ";") + "}"
}

// depth is the deepest nesting under the nodes, and the line where it is.
func depth(nodes []*node) (int, int) {
	best, line := 0, 0
	for _, n := range nodes {
		d, l := depth(n.Children)
		if d+1 > best {
			best, line = d+1, l
			if l == 0 {
				line = n.Line
			}
		}
	}
	return best, line
}

// lineCount is the number of template lines the tree holds.
func lineCount(nodes []*node) int {
	n := 0
	for _, c := range nodes {
		n += c.size
	}
	return n
}

// walkNodes calls fn for every node of the trees.
func walkNodes(nodes []*node, fn func(*node)) {
	for _, n := range nodes {
		fn(n)
		walkNodes(n.Children, fn)
	}
}
