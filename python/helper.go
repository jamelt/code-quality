package python

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/pkg/errors"

	"codequality/measured"
)

// measureScript is the stdlib-only helper the project's interpreter runs.
//
//go:embed helper/measure.py
var measureScript []byte

// measures is the helper's output.
type measures struct {
	Python string           `json:"python"`
	Files  []measured.Facts `json:"files"`
}

type helperFile struct {
	Rel string `json:"rel"`
	Abs string `json:"abs"`
	Mod string `json:"mod"`
}

// measure runs the helper with the project's interpreter (-I: the target
// repository cannot shadow the standard library) over files.
func measure(ctx context.Context, p *project, files []measured.Source) (*measures, error) {
	py, err := p.tool("python")
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "codequality-py-")
	if err != nil {
		return nil, errors.Wrap(err, "helper directory")
	}
	defer os.RemoveAll(dir)
	script := filepath.Join(dir, "measure.py")
	if err := os.WriteFile(script, measureScript, 0o600); err != nil {
		return nil, errors.Wrap(err, "write helper")
	}
	req := struct {
		Files []helperFile `json:"files"`
	}{}
	for _, f := range files {
		req.Files = append(req.Files, helperFile{Rel: f.Rel, Abs: f.Abs, Mod: f.Mod})
	}
	in, err := json.Marshal(req)
	if err != nil {
		return nil, errors.Wrap(err, "encode helper request")
	}
	cmd := exec.CommandContext(ctx, py, "-I", script)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(in)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.Wrapf(err, "python helper (%s): %s", py, strings.TrimSpace(stderr.String()))
	}
	var m measures
	return &m, errors.Wrap(json.Unmarshal(out, &m), "read python helper output")
}
