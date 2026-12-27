package report

import (
	"encoding/json"
	"io"

	"codequality/model"
)

// jsonReport is the machine-readable report: every finding, uncapped.
type jsonReport struct {
	Root       string          `json:"root"`
	Files      int             `json:"files"`
	Lines      int             `json:"lines"`
	ElapsedMs  int64           `json:"elapsedMs"`
	Ratchet    string          `json:"ratchet,omitempty"`
	Counts     map[string]int  `json:"counts"`
	ReportOnly map[string]bool `json:"reportOnly"`
	Score      model.Score     `json:"score"`
	NewDebt    float64         `json:"newDebtMinutes,omitempty"`
	Notes      []string        `json:"notes,omitempty"`
	Packages   []PackageRow    `json:"packages"`
	Findings   []model.Finding `json:"findings"`
	New        []model.Finding `json:"new,omitempty"`
}

// JSON writes res with every finding.
func JSON(w io.Writer, res *model.Result) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(jsonReport{
		Root: res.Root, Files: res.Files, Lines: res.Lines,
		ElapsedMs: res.Elapsed.Milliseconds(), Ratchet: res.Ratchet,
		Counts: Counts(res.Findings), ReportOnly: res.ReportOnly, Packages: Packages(res.Findings, notRanking(res), res.PackageScores),
		Score: res.Score, NewDebt: res.NewDebt, Notes: res.Notes,
		Findings: res.Findings, New: res.New,
	})
}
