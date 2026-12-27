package measured

import (
	"context"

	"codequality/llm"
	"codequality/model"
)

// Advice is what to ask a model, and who to ask.
type Advice struct {
	Runner *llm.Runner
	Checks []llm.Check
}

// AddTo asks the checks and adds the model's advice to the result as
// report-only findings, listed as new in a ratchet run since they are about
// the change.
func (a Advice) AddTo(ctx context.Context, res *model.Result) error {
	adv, err := a.Runner.Run(ctx, a.Checks)
	if err != nil {
		return err
	}
	res.Findings = append(res.Findings, adv.Findings...)
	if res.Ratchet != "" {
		res.New = append(res.New, adv.Findings...)
	}
	res.Notes = append(res.Notes, adv.Notes...)
	return nil
}
