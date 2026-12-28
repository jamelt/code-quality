package main

import "runtime/debug"

// revision is the commit this binary was built from, ending the last line of
// output so a caller can tell which build ran.
var revision = buildRevision(readBuildInfo())

// readBuildInfo is what Go stamped into the binary, nil when it has none.
func readBuildInfo() *debug.BuildInfo {
	info, _ := debug.ReadBuildInfo()
	return info
}

// buildRevision is the full commit Go stamped into the binary, with "+dirty"
// when the tree it was built from had uncommitted changes, or "unknown" when
// the build carries no commit (go run, go test, sources without git).
func buildRevision(info *debug.BuildInfo) string {
	if info == nil {
		return "unknown"
	}
	settings := map[string]string{}
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	commit := settings["vcs.revision"]
	switch {
	case commit == "":
		return "unknown"
	case settings["vcs.modified"] == "true":
		return commit + "+dirty"
	}
	return commit
}

// stamped is a verdict line with the binary's revision as its last field.
func stamped(verdict string) string {
	return verdict + " revision=" + revision
}
