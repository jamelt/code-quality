package measured

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
)

func TestJudgeUsesTheLanguagesWords(t *testing.T) {
	signature := config.Rule{Enabled: true, MaxParams: 3}
	flags := config.Rule{Enabled: true}
	off := config.Rule{}
	j := Judge{
		Rules: RuleSet{
			Funlen: &off, Gocyclo: &off, Nestif: &off, Signature: &signature, FlagParam: &flags, CommentDensity: &off,
			RestateDoc: &off, Stepdown: &off, Cohesion: &off, Passthrough: &off, Setter: &off, TypeSize: &off,
			Condition: &off, Negation: &off, NoiseComment: &off, FileSize: &off, MagicStrings: &off,
		},
		Applies: func(r *config.Rule, _ string) bool { return r.Enabled },
		Words:   Words{Self: "this", Doc: "Javadoc", Bool: "boolean", State: "fields"},
	}
	got := j.Findings(&Facts{File: "a/C.java", Functions: []Function{
		{Qualname: "C.f", Line: 3, End: 5, Params: 4, Flags: []string{"v"}},
	}})
	require.Len(t, got, 2)
	assert.Equal(t, model.Finding{
		Rule: model.RuleSignature, File: "a/C.java", Package: "a", Func: "C.f", Line: 3, EndLine: 5, Value: 4, Limit: 3,
		Message: got[0].Message,
	}, got[0])
	assert.Equal(t, model.RuleFlagParam, got[1].Rule)
	assert.Contains(t, got[1].Message, "boolean parameter v selects behaviour")
}
