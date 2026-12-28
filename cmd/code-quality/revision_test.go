package main

import (
	"bytes"
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildRevision(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	build := func(kv ...string) *debug.BuildInfo {
		info := &debug.BuildInfo{}
		for i := 0; i < len(kv); i += 2 {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: kv[i], Value: kv[i+1]})
		}
		return info
	}
	assert.Equal(t, commit, buildRevision(build("vcs.revision", commit, "vcs.modified", "false")))
	assert.Equal(t, commit+"+dirty", buildRevision(build("vcs.revision", commit, "vcs.modified", "true")))
	assert.Equal(t, "unknown", buildRevision(build()))
	assert.Equal(t, "unknown", buildRevision(nil))
}

func TestVerdictLinesEndWithTheRevision(t *testing.T) {
	saved := revision
	t.Cleanup(func() { revision = saved })
	revision = "abc123"
	dir := tree(t, map[string]string{"a.go": "package a\n"})
	for _, args := range [][]string{{"go"}, {"check"}, {"check", "--fail"}} {
		var buf bytes.Buffer
		cmd := newCommand(&buf)
		cmd.SetArgs(append(args, "--root", dir))
		assert.NoError(t, cmd.Execute())
		assert.Regexp(t, `CODEQUALITY REPORT [^\n]* revision=abc123\n$`, buf.String(), "%v", args)
	}
}
