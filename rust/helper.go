package rust

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pkg/errors"

	"codequality/base"
	"codequality/measured"
)

const (
	helperName = "code-quality-rust-helper"
	protocol   = 1
)

type span struct {
	Line, End int
	From, To  int // byte offsets, end exclusive
}

type function struct {
	measured.Function
	Name      string `json:"name"`
	Test      bool
	Cognitive int
	RawLines  int `json:"raw_lines"`
}

type importSite struct {
	measured.Import
	Test bool
}

type earlyExit struct {
	Span     span
	Function string
	Test     bool
}

type facts struct {
	Version      int
	File         string
	Lines        int
	CodeLines    int `json:"code_lines"`
	Generated    bool
	Test         bool
	Error        *measured.ParseError
	Functions    []function
	Imports      []importSite
	EarlyReturns []earlyExit `json:"early_returns"`
	Tests        []span
}

type input struct {
	measured.Source
	body  []byte
	facts facts
}

type request struct {
	Version int    `json:"version"`
	File    string `json:"file"`
	Edition int    `json:"edition"`
	Source  string `json:"source"`
}

// FindHelper locates an installed analyzer outside the checked repository.
func FindHelper(root string) (string, error) {
	bin := filepath.Join(base.ToolsDir(), helperName)
	if _, err := os.Lstat(bin); os.IsNotExist(err) {
		bin, err = exec.LookPath(helperName)
		if err != nil {
			return "", errors.New("Rust checker needs code-quality-rust-helper: run make rust-tools in the code-quality checkout")
		}
	}
	bin, err := base.ExternalExecutable(root, bin)
	return bin, errors.Wrap(err, "Rust helper: run make rust-tools in the code-quality checkout")
}

func loadInputs(root string, files []measured.Source) ([]input, error) {
	if len(files) == 0 {
		return nil, nil
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	var inputs []input
	for _, file := range files {
		raw, err := dir.ReadFile(filepath.FromSlash(file.Rel))
		if err != nil {
			return nil, errors.Wrapf(err, "read Rust source %s", file.Rel)
		}
		inputs = append(inputs, input{Source: file, body: raw})
	}
	return inputs, nil
}

func (c *checker) measure(ctx context.Context, files []input) error {
	var stdin bytes.Buffer
	pending, err := encodeRequests(&stdin, files, c.editions)
	if err != nil || len(pending) == 0 {
		return err
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, c.bin)
	cmd.Dir = filepath.Dir(c.bin)
	cmd.Stdin, cmd.Stderr = &stdin, &stderr
	output, err := cmd.Output()
	if err != nil {
		return errors.Wrapf(err, "Rust helper: %s", strings.TrimSpace(stderr.String()))
	}
	return decodeFacts(output, pending)
}

func encodeRequests(out io.Writer, files []input, editions map[string]int) ([]*input, error) {
	encode := json.NewEncoder(out)
	var pending []*input
	for i := range files {
		file := &files[i]
		if !utf8.Valid(file.body) {
			file.facts = facts{File: file.Rel, Lines: lineCount(file.body),
				Error: &measured.ParseError{Line: 1, Msg: "Rust source must be valid UTF-8"}}
			continue
		}
		msg := request{Version: protocol, File: file.Rel, Edition: editions[file.Rel], Source: string(file.body)}
		if err := encode.Encode(msg); err != nil {
			return nil, errors.Wrap(err, "write Rust helper request")
		}
		pending = append(pending, file)
	}
	return pending, nil
}

func decodeFacts(raw []byte, pending []*input) error {
	decode := json.NewDecoder(bytes.NewReader(raw))
	for _, file := range pending {
		var result facts
		if err := decode.Decode(&result); err != nil {
			return errors.Wrapf(err, "read Rust helper response for %s", file.Rel)
		}
		if err := validateFacts(file, result); err != nil {
			return err
		}
		file.facts = result
		file.Test = file.Test || result.Test
	}
	var extra json.RawMessage
	if err := decode.Decode(&extra); err != io.EOF {
		return errors.New("Rust helper returned extra output")
	}
	return nil
}

func validateFacts(file *input, result facts) error {
	if result.Version != protocol || result.File != file.Rel {
		return errors.Errorf("unexpected Rust helper response for %s: protocol %d, file %q; run make rust-tools",
			file.Rel, result.Version, result.File)
	}
	if result.Lines != lineCount(file.body) || result.CodeLines < 0 || result.CodeLines > result.Lines {
		return errors.Errorf("invalid Rust helper line counts for %s", file.Rel)
	}
	for _, area := range result.Tests {
		if area.From < 0 || area.To < area.From || area.To > len(file.body) ||
			area.Line < 1 || area.End < area.Line || area.End > result.Lines {
			return errors.Errorf("invalid Rust helper span for %s", file.Rel)
		}
	}
	return nil
}

func lineCount(body []byte) int {
	if len(body) == 0 {
		return 0
	}
	lines := bytes.Count(body, []byte("\n"))
	if body[len(body)-1] != '\n' {
		lines++
	}
	return lines
}
