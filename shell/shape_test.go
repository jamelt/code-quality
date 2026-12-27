package shell

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/model"
)

func TestShapeRules(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{"else after exit", "f() {\n  if a; then\n    exit 1\n  else\n    b\n  fi\n}\n", []string{"earlyreturn:f"}},
		{"elif after return", "f() {\n  if a; then return 1; elif b; then c; fi\n}\n", []string{"earlyreturn:f"}},
		{"else after continue in a loop", "f() {\n  for x in y; do if a; then continue; else b; fi; done\n}\n", []string{"earlyreturn:f"}},
		{"else after a fail helper is needed", "f() {\n  if a; then fail x; else b; fi\n}\n", nil},
		{"guard clause without else", "f() {\n  if a; then exit 1; fi\n  b\n}\n", nil},
		{"four positional parameters", "f() {\n  echo \"$1 $2 $3 ${4:-x}\"\n}\n", []string{"signature:f"}},
		{"three, and $@ and $#", "f() {\n  echo \"$1 $2 $3 $@ $#\"\n}\n", nil},
		{"script arguments are not a signature", "echo \"$1 $2 $3 $4 $5\"\n", nil},
		{"flag compared in [[ ]]", "f() {\n  if [[ $2 == true ]]; then a; fi\n}\n", []string{"flagparam:f"}},
		{"local copy compared in [ ]", "f() {\n  local dry=\"${1:-false}\"\n  if [ \"$dry\" = \"false\" ]; then a; fi\n}\n", []string{"flagparam:f"}},
		{"flag run as a command", "f() {\n  local verbose=$1\n  if \"$verbose\"; then a; fi\n}\n", []string{"flagparam:f"}},
		{"global flag is fine", "f() {\n  if [[ $DRY_RUN == true ]]; then a; fi\n}\n", nil},
		{"parameter compared with a word", "f() {\n  if [[ $1 == start ]]; then a; fi\n}\n", nil},
		{"comment restates the name", "# deploy_app deploys the app.\ndeploy_app() {\n  a\n}\n", []string{"restatedoc:deploy_app"}},
		{"comment says why", "# Runs before the network is up, so no DNS here.\ndeploy_app() {\n  a\n}\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, shapeRules(t, tt.src))
		})
	}
}

// shapeRules lists rule:line for the shape findings in src.
func shapeRules(t *testing.T, src string) []string {
	t.Helper()
	s, err := ParseBytes("t.sh", []byte("#!/bin/bash\n"+src))
	require.NoError(t, err)
	var out []string
	for _, f := range newChecker(t).Script(s) {
		switch f.Rule {
		case model.RuleEarlyReturn, model.RuleSignature, model.RuleFlagParam, model.RuleRestateDoc:
			out = append(out, f.Rule+":"+f.Func)
		}
	}
	return out
}

func TestStepdown(t *testing.T) {
	src := "die() {\n  echo \"$1\"\n  exit 1\n}\n" +
		"setup_env() {\n  load || die x\n}\n" +
		"main() {\n  setup_env\n  load\n}\n" +
		"load() {\n  true\n}\n" +
		"@test \"runs\" {\n  helper\n}\n" +
		"helper() {\n  true\n}\n" +
		"log_line() {\n  echo\n}\n" +
		"log_line start\n" +
		"report() {\n  log_line\n}\n" +
		"main \"$@\"\n"
	s, err := ParseBytes("t.bats", []byte(src))
	require.NoError(t, err)
	var got []string
	for _, f := range newChecker(t).Script(s) {
		if f.Rule == model.RuleStepdown {
			got = append(got, f.Func)
		}
	}
	// die and setup_env are above their callers; load sits below setup_env,
	// its first caller; the test calls helper below it; log_line runs at the
	// top level before report.
	assert.Equal(t, []string{"die", "setup_env"}, got)
}

func TestReadability(t *testing.T) {
	src := "# ----- setup -----\n" +
		"f() {\n" +
		"  if [[ $1 -gt 5 && $2 == a || $3 == b && $4 == c || $5 == d ]]; then\n" +
		"    echo hi\n" +
		"  fi # end if\n" +
		"  if ! g; then\n    a\n  else\n    b\n  fi\n" +
		"  if ! g; then\n    a\n  fi\n" +
		"  (( $# > 1 ))\n" +
		"}\n"
	s, err := ParseBytes("t.sh", []byte("#!/bin/bash\n"+src))
	require.NoError(t, err)
	var got []string
	for _, f := range newChecker(t).Script(s) {
		switch f.Rule {
		case model.RuleMnd, model.RuleCondition, model.RuleNegation, model.RuleNoiseComment:
			got = append(got, fmt.Sprintf("%s:%d", f.Rule, f.Line))
		}
	}
	assert.ElementsMatch(t, []string{"noisecomment:2", "condition:4", "mnd:4", "noisecomment:6", "negation:7"}, got,
		"5 is magic, 1 is not; an if ! without an else is fine")
}
