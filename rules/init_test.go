package rules

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/model"
)

func TestInitReportsRiskyOperations(t *testing.T) {
	f := parse(t, "p/start.go", `package p

import (
	"flag"
	. "log"
	"net"
	host "os"
)

func init() {
	go work()
	host.Exit(1)
	Fatal("startup failed")
	flag.Parse()
	_, _ = host.LookupEnv("MODE")
	_, _ = host.ReadFile("config")
	_, _ = net.Dial("tcp", "localhost:8080")
}

func init() {
	_ = host.Getenv("PROFILE")
}

func work() {}
`)
	findings := only(New(defaults(t)).File(f), model.RuleInit)
	want := []string{"go", "os.Exit", "log.Fatal", "flag.Parse", "os.LookupEnv", "os.ReadFile", "net.Dial", "os.Getenv"}
	require.Len(t, findings, len(want))
	for i, finding := range findings {
		assert.Equal(t, want[i], finding.KeyDetail)
		assert.Equal(t, "init", finding.Func)
		assert.Equal(t, "p/start.go", finding.File)
		assert.Contains(t, finding.Message, "Move it to explicit startup.")
	}
	assert.Equal(t, 11, findings[0].Line)
	assert.Equal(t, 17, findings[6].Line)
	assert.Equal(t, 21, findings[7].Line)
}

func TestInitIgnoresRegistrationAndShadowedImports(t *testing.T) {
	f := parse(t, "p/start.go", `package p

import (
	"database/sql"
	"database/sql/driver"
	"flag"
	"image"
	"os"
)

type worker struct{}

func (worker) init() { os.Exit(1) }
func (worker) Exit(int) {}

func init() {
	flag.String("mode", "", "mode")
	image.RegisterFormat("example", "magic", nil, nil)
	sql.Register("example", exampleDriver{})
	{
		os := worker{}
		os.Exit(1)
	}
}

type exampleDriver struct{ driver.Driver }
`)
	assert.Empty(t, only(New(defaults(t)).File(f), model.RuleInit))
}

func TestInitFollowsInvokedLiterals(t *testing.T) {
	f := parse(t, "p/start_test.go", `package p

import "os"

func init() {
	save(func() { os.Exit(1) })
	(func() { os.Getenv("MODE") })()
	defer func() { os.Unsetenv("MODE") }()
	go func() { os.Exit(1) }()
}

func save(func()) {}
`)
	findings := only(New(defaults(t)).File(f), model.RuleInit)
	require.Len(t, findings, 3)
	assert.Equal(t, "os.Getenv", findings[0].KeyDetail)
	assert.Equal(t, "os.Unsetenv", findings[1].KeyDetail)
	assert.Equal(t, "go", findings[2].KeyDetail)
}
