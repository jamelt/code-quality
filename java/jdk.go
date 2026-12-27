// Package java checks Java code on the same debt scale as every language: an
// embedded helper on the JDK's own parser measures what no maintained tool
// computes the way the shared rules do, and PMD covers cognitive complexity,
// duplication and unused code.
package java

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pkg/errors"
)

// minJDK is the oldest JDK that runs the helper.
const minJDK = 17

// JDK is the Java development kit that parses the code.
type JDK struct {
	Java, Javac string
	Version     int
}

var javacVersion = regexp.MustCompile(`javac (\d+)(?:\.(\d+))?\S*`)

// FindJDK is the JDK in $JAVA_HOME, else the one on PATH.
func FindJDK(ctx context.Context) (JDK, error) {
	java, javac, err := jdkTools()
	if err != nil {
		return JDK{}, err
	}
	out, err := exec.CommandContext(ctx, javac, "-version").CombinedOutput()
	if err != nil {
		return JDK{}, errors.Wrapf(err, "%s -version", javac)
	}
	m := javacVersion.FindSubmatch(out)
	if m == nil {
		return JDK{}, errors.Errorf("%s -version printed no version: %s", javac, strings.TrimSpace(string(out)))
	}
	version := atoi(m[1])
	if version == 1 { // 1.8 and older name the release second
		version = atoi(m[2])
	}
	if version < minJDK {
		return JDK{}, errors.Errorf("checking Java needs a JDK %d or newer, and %s is %s: set JAVA_HOME to a newer JDK",
			minJDK, javac, m[0])
	}
	return JDK{Java: java, Javac: javac, Version: version}, nil
}

// atoi reads digits the version pattern matched; none is 0.
func atoi(digits []byte) int {
	n, err := strconv.Atoi(string(digits))
	if err != nil {
		return 0
	}
	return n
}

// jdkTools are the java and javac programs of $JAVA_HOME, else of PATH.
func jdkTools() (string, string, error) {
	if home := os.Getenv("JAVA_HOME"); home != "" {
		java, javac := filepath.Join(home, "bin", "java"), filepath.Join(home, "bin", "javac")
		if _, err := os.Stat(javac); err != nil {
			return "", "", errors.Errorf("JAVA_HOME %s has no bin/javac: set it to a JDK %d or newer", home, minJDK)
		}
		return java, javac, nil
	}
	java, javaErr := exec.LookPath("java")
	javac, javacErr := exec.LookPath("javac")
	if javaErr != nil || javacErr != nil {
		return "", "", errors.Errorf("checking Java needs a JDK %d or newer: set JAVA_HOME or put java and javac on PATH", minJDK)
	}
	return java, javac, nil
}
