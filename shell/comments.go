package shell

import (
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// commandWords are commands that, written with flags or paths, mark a
// comment as code rather than prose.
var commandWords = map[string]bool{
	"rm": true, "cp": true, "mv": true, "mkdir": true, "cd": true, "chmod": true, "chown": true,
	"ln": true, "tar": true, "git": true, "docker": true, "podman": true, "make": true, "go": true,
	"npm": true, "curl": true, "wget": true, "sed": true, "awk": true, "grep": true, "find": true,
	"sudo": true, "systemctl": true, "launchctl": true, "kill": true, "source": true, "set": true,
	"echo": true, "printf": true, "export": true, "local": true, "exit": true, "return": true,
}

// commentBlock is a run of comments on consecutive lines.
type commentBlock struct {
	line, end int
	text      []string
}

// comments lists the script's comments, without the shebang.
func comments(file *syntax.File) []syntax.Comment {
	var out []syntax.Comment
	syntax.Walk(file, func(n syntax.Node) bool {
		if c, ok := n.(*syntax.Comment); ok && (c.Hash.Line() != 1 || !strings.HasPrefix(c.Text, "!")) {
			out = append(out, *c)
		}
		return true
	})
	return out
}

// blocks groups comments on consecutive lines.
func blocks(cs []syntax.Comment) []commentBlock {
	var out []commentBlock
	for _, c := range cs {
		line := int(c.Hash.Line())
		if n := len(out); n > 0 && out[n-1].end == line-1 {
			out[n-1].end = line
			out[n-1].text = append(out[n-1].text, c.Text)
			continue
		}
		out = append(out, commentBlock{line: line, end: line, text: []string{c.Text}})
	}
	return out
}

// isCode reports whether a comment block is commented-out shell rather
// than prose: it must parse, and show shell syntax that prose does not use.
func isCode(text []string) bool {
	joined := strings.Join(text, "\n")
	if strings.Contains(joined, "shellcheck ") {
		return false
	}
	file, err := syntax.NewParser().Parse(strings.NewReader(joined), "")
	if err != nil || len(file.Stmts) == 0 {
		return false
	}
	code := false
	syntax.Walk(file, func(n syntax.Node) bool {
		code = code || codeNode(n)
		return !code
	})
	return code
}

func codeNode(n syntax.Node) bool {
	switch x := n.(type) {
	case *syntax.IfClause, *syntax.WhileClause, *syntax.ForClause, *syntax.CaseClause,
		*syntax.FuncDecl, *syntax.TestClause, *syntax.DeclClause, *syntax.ArithmCmd,
		*syntax.ParamExp, *syntax.CmdSubst, *syntax.ArithmExp, *syntax.ProcSubst:
		return true
	case *syntax.BinaryCmd:
		return x.Op == syntax.AndStmt || x.Op == syntax.OrStmt || x.Op == syntax.Pipe
	case *syntax.CallExpr:
		return codeCall(x)
	}
	return false
}

// codeCall spots a known command used like code: with a flag, a path or,
// for exit and return, a status number. "echo the value" stays prose.
func codeCall(call *syntax.CallExpr) bool {
	if len(call.Args) == 0 {
		return len(call.Assigns) > 0
	}
	name := call.Args[0].Lit()
	if !commandWords[name] {
		return false
	}
	for _, w := range call.Args[1:] {
		arg := w.Lit()
		if strings.HasPrefix(arg, "-") || strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, "./") {
			return true
		}
		if _, err := strconv.Atoi(arg); err == nil && (name == "exit" || name == "return") {
			return true
		}
	}
	return false
}

// commentLinesIn counts comment lines strictly inside lines first..last.
func commentLinesIn(cs []syntax.Comment, first, last int) int {
	n := 0
	for _, c := range cs {
		if line := int(c.Hash.Line()); line > first && line < last {
			n++
		}
	}
	return n
}
