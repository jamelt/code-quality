package i18n

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
	"codequality/ratchet"
)

func TestPhraseID(t *testing.T) {
	tests := []struct {
		text  string
		words int
		want  string
		ok    bool
	}{
		{"Yes", 4, "yes", true},
		{"Getting started", 4, "getting_started", true},
		{"Access Denied", 4, "access_denied", true},
		{"Don't save", 4, "dont_save", true},
		{"Adapter Pack(s)", 4, "adapter_pack_s", true},
		{"Start the stack before you upgrade.", 4, "", false},           // sentence
		{"Upgrade complete.", 4, "", false},                             // ends like a sentence
		{"{n} Accounts", 4, "", false},                                  // placeholder
		{"No Accounts | {n} Account", 4, "", false},                     // plural forms
		{"Run %s now", 4, "", false},                                    // printf
		{"one two three four five", 4, "", false},                       // more than 4 words
		{"one two three four", 3, "", false},                            // a stricter limit
		{"one two three four five", 5, "one_two_three_four_five", true}, // and a looser one
		{"42", 4, "", false},                                            // no letters
	}
	for _, tt := range tests {
		t.Run(tt.text+" limit "+strconv.Itoa(tt.words), func(t *testing.T) {
			got, ok := phraseID(tt.text, tt.words)
			assert.Equal(t, tt.ok, ok)
			if tt.ok {
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

func TestJudgeReportsEveryEntry(t *testing.T) {
	base, err := parseCatalog("yes: \"Yes\"\nsetting_account: Account\nold_bad: Some Label\n")
	require.NoError(t, err)
	head, err := parseCatalog(`yes: "Yes"
setting_account: Account
old_bad: Some Label
answer_yes: "yes"
getting_started: Getting started
getting_started_description: Install the app, then open the settings page to start the service.
upgrade_done_title: Upgrade finished
new_one: Fresh text
new_two: fresh  TEXT
`)
	require.NoError(t, err)

	fs := msgIDRule{rel: "en.yml", words: 4}.judge(head, base)

	var msgs []string
	for _, f := range fs {
		assert.Equal(t, "msgid", f.Rule)
		msgs = append(msgs, f.Pos()+": "+f.Message)
	}
	assert.Equal(t, []string{
		`en.yml:2: short phrase "Account": its ID must be account (the phrase in snake_case), not setting_account`,
		`en.yml:3: short phrase "Some Label": its ID must be some_label (the phrase in snake_case), not old_bad`,
		"en.yml:4: answer_yes repeats the text of yes; reuse yes and delete answer_yes",
		`en.yml:7: short phrase "Upgrade finished": its ID must be upgrade_finished (the phrase in snake_case), not upgrade_done_title`,
		`en.yml:8: short phrase "Fresh text": its ID must be fresh_text (the phrase in snake_case), not new_one`,
		"en.yml:9: new_two repeats the text of new_one; reuse new_one and delete new_two",
	}, msgs, "the full report judges every entry, legacy debt included; sentences only get the reuse check")
}

func TestKeepPrefixesAreReserved(t *testing.T) {
	head, err := parseCatalog(`theme: Theme
setting_theme: Theme
setting_account: Account
setting_url: URL
url: URL
`)
	require.NoError(t, err)

	fs := msgIDRule{rel: "en.yml", words: 4, keep: []string{"setting_"}}.judge(head, head)

	var msgs []string
	for _, f := range fs {
		msgs = append(msgs, f.Pos()+": "+f.Message)
	}
	assert.Empty(t, msgs, "setting_ IDs are reserved for the settings page: never flagged, never offered for reuse, and a plain ID may share their text")
}

func TestNewEntryIsFlaggedWhereverItIsInserted(t *testing.T) {
	// In ratchet mode the new ID is judged against the base, position
	// independent, like the gate.
	base := mustCatalog(t, "yes: \"Yes\"\n")
	for name, head := range map[string]string{
		"above": "answer_yes: \"yes\"\nyes: \"Yes\"\n",
		"below": "yes: \"Yes\"\nanswer_yes: \"yes\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			fs := msgIDRule{rel: "en.yml", words: 4}.judge(mustCatalog(t, head), base)
			require.Len(t, fs, 1, "the duplicate is flagged exactly once")
			assert.Equal(t, "answer_yes", fs[0].Func)
			assert.Contains(t, fs[0].Message, "answer_yes repeats the text of yes")
		})
	}
}

func mustCatalog(t *testing.T, data string) *catalog {
	t.Helper()
	c, err := parseCatalog(data)
	require.NoError(t, err)
	return c
}

func TestRunDiffRatchetFailsOnlyNewIDs(t *testing.T) {
	dir := gitRepo(t, map[string]string{"static/locale/en.yml": "yes: \"Yes\"\nsetting_account: Account\nold_bad: Some Label\n"})
	require.NoError(t, os.WriteFile(filepath.Join(dir, "static/locale/en.yml"), []byte(`yes: "Yes"
setting_account: Account
old_bad: Some Label
answer_yes: "yes"
getting_started: Getting started
upgrade_done_title: Upgrade finished
new_one: Fresh text
new_two: fresh  TEXT
`), 0o644))
	res, err := Run(cfgWithCatalog("static/locale/en.yml"), Options{Root: dir, DiffRef: "main"})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"setting_account", "old_bad", "answer_yes", "upgrade_done_title", "new_one", "new_two"}, idsOf(res.Findings))
	assert.ElementsMatch(t, []string{"answer_yes", "upgrade_done_title", "new_one", "new_two"}, idsOf(res.New))
	assert.Equal(t, 20.0, res.NewDebt, "four new findings at five minutes")
	assert.Less(t, res.NewDebt, res.Score.DebtMinutes, "legacy debt is not new")
	assert.Contains(t, res.Ratchet, "changes since main")
	assert.Len(t, res.Failing(), 4, "in ratchet mode the new findings are what fails")
}

func TestRunBaselineRatchet(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "locale"), 0o755))
	write := func(body string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "locale/en.yml"), []byte(body), 0o644))
	}
	write("old_bad: Some Label\n")
	base := filepath.Join(t.TempDir(), "b.json")
	cfg := cfgWithCatalog("locale/en.yml")

	res, err := Run(cfg, Options{Root: dir})
	require.NoError(t, err)
	require.Len(t, res.Findings, 1)
	require.NoError(t, ratchet.Write(base, res.Findings))

	write("old_bad: Some Label\nnew_one: Fresh text\n")
	res, err = Run(cfg, Options{Root: dir, Baseline: base})
	require.NoError(t, err)
	assert.Equal(t, []string{"new_one"}, idsOf(res.New))
	assert.Contains(t, res.Ratchet, "baseline "+base)
}

func TestRunNotesWhenThereIsNoCatalogue(t *testing.T) {
	res, err := Run(config.Default(), Options{Root: t.TempDir()})
	require.NoError(t, err)
	assert.Empty(t, res.Findings)
	require.Len(t, res.Notes, 1)
	assert.Contains(t, res.Notes[0], "no catalogue")
}

func TestParseCatalogRejectsNonMap(t *testing.T) {
	_, err := parseCatalog("- a\n- b\n")
	assert.Error(t, err)
}

func TestParseCatalogKeepsOrderAndLines(t *testing.T) {
	c, err := parseCatalog("b: Two\na: One\n")
	require.NoError(t, err)
	assert.Equal(t, []entry{{id: "b", text: "Two", line: 1}, {id: "a", text: "One", line: 2}}, c.entries)
}

// cfgWithCatalog is the built-in config pointed at the test's catalogue.
func cfgWithCatalog(rel string) *config.Config {
	cfg := config.Default()
	cfg.I18N.Catalog = rel
	return cfg
}

func idsOf(fs []model.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Func)
	}
	return out
}

// gitRepo is a throwaway git repository whose base commit holds files.
func gitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for rel, body := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644))
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "base"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	return dir
}

func TestKeepPrefixesStillJudgePlainDuplicates(t *testing.T) {
	head, err := parseCatalog(`theme: Theme
setting_theme: Theme
colour_theme: Theme
`)
	require.NoError(t, err)

	fs := msgIDRule{rel: "en.yml", words: 4, keep: []string{"setting_"}}.judge(head, head)

	var msgs []string
	for _, f := range fs {
		msgs = append(msgs, f.Pos()+": "+f.Message)
	}
	assert.Equal(t, []string{
		"en.yml:3: colour_theme repeats the text of theme; reuse theme and delete colour_theme",
	}, msgs, "two plain IDs with one text are still a duplicate; the setting_ ID is never the one to reuse")
}
