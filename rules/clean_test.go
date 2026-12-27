package rules

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codequality/config"
	"codequality/model"
	"codequality/source"
)

// The advice after the counts (2026-12-03): toward a method on the owning
// type, an existing type or a split, never a one-call bag of arguments.
const (
	goP = "make it a method on the type that owns this data, pass a type that already models it, or split the function (a new struct only for a real concept with its own behaviour, not a bag of arguments for one call)"
	goR = "return a type that models the result, make it a method that updates its receiver, or split the function (not a bag of values for one call)"
)

func TestSignatures(t *testing.T) {
	src := `package p

import "context"

func Many(a, b, c int, d, e string, f bool, g error) {}

func Four(a, b, c, d int) {}

func Results() (int, int, int, error) { return 0, 0, 0, nil }

func Three() (a, b, c string, err error) { return "", "", "", nil }

func Pair() (a, b string, err error) { return "", "", nil }

func NoErr() (int, int, int) { return 0, 0, 0 }

func CtxLast(name string, ctx context.Context) {}

func Fine(ctx context.Context, a, b int) (int, error) { return 0, nil }
`
	cfg := defaults(t)
	fs := signatures(parse(t, "p.go", src), &cfg.Rules.Signature)
	assert.Equal(t, []string{
		"7 parameters (> 3); " + goP,
		"4 parameters (> 3); " + goP,
		"3 results (> 2, a final error not counted); " + goR,
		"3 results (> 2, a final error not counted); " + goR,
		"3 results (> 2, a final error not counted); " + goR,
		"context.Context must be the first parameter",
	}, messages(fs), "four parameters and three results are over the limit, a final error not counted; Pair and Fine sit on it and pass")
}

func TestSignatures_Constructors(t *testing.T) {
	src := `package p

type Svc struct{}

func NewSvc(a, b, c, d, e int) *Svc { return &Svc{} }

func newSvc(a, b, c, d int) (*Svc, error) { return &Svc{}, nil }

func NewNothing(a, b, c, d int) {}

func (s *Svc) NewChild(a, b, c, d int) *Svc { return s }

func ProvideSvc(a, b, c, d int) *Svc { return &Svc{} }

func Build(a, b, c, d int) *Svc { return &Svc{} }
`
	cfg, err := config.Parse([]byte("rules:\n  signature:\n    constructors: '^(New|new|Provide)[A-Z]'\n"), "constructors")
	require.NoError(t, err)
	fs := signatures(parse(t, "p.go", src), &cfg.Rules.Signature)
	assert.Equal(t, []string{
		"4 parameters (> 3); " + goP,
		"4 parameters (> 3); " + goP,
		"4 parameters (> 3); " + goP,
	}, messages(fs), "NewSvc, newSvc and ProvideSvc are constructors; NewNothing returns nothing, NewChild has a receiver and Build is not named as one")
	assert.Len(t, signatures(parse(t, "p.go", src), &defaults(t).Rules.Signature), 6,
		"without the setting every function over the limit counts")
}

func messages(fs []model.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Message)
	}
	return out
}

func TestEarlyReturns(t *testing.T) {
	src := `package p

func A(x int) int {
	if x > 0 {
		return 1
	} else {
		x++
	}
	return x
}

func B(xs []int) {
	for _, x := range xs {
		if x > 0 {
			println(x)
		} else {
			continue
		}
	}
}

func C(x int) int {
	if v := x * 2; v > 3 {
		return v
	} else {
		return 0
	}
}

func D(x int) {
	if x > 0 {
		println(1)
	} else if x < 0 {
		return
	}
}
`
	fs := earlyReturns(parse(t, "p.go", src), nil)
	require.Len(t, fs, 2, "init statements and else-if chains are left alone")
	assert.Equal(t, "A", fs[0].Func)
	assert.Contains(t, fs[0].Message, "ends in return; drop the else")
	assert.Equal(t, "B", fs[1].Func)
	assert.Contains(t, fs[1].Message, "invert the condition and continue early")
}

func TestFlagParams(t *testing.T) {
	src := `package p

func Save(path string, force, verbose bool, dryRun bool) {
	if !force && path == "" {
		return
	}
	if (dryRun) {
		return
	}
	println(verbose)
}

func Toggle(on bool) bool { return !on }
`
	fs := flagParams(parse(t, "p.go", src), nil)
	require.Len(t, fs, 2, "a bool that is only passed on or returned is not a flag")
	assert.Contains(t, fs[0].Message, "parameter force")
	assert.Contains(t, fs[1].Message, "parameter dryRun")
}

func TestFlagParamsInLoopsAndSwitches(t *testing.T) {
	src := `package p

func Pick(strict bool, n int) int {
	switch {
	case !strict:
		return 0
	}
	return n
}

func Wait(done bool) {
	for !done {
		println()
	}
}

func Mode(fast bool) string {
	switch fast {
	case true:
		return "fast"
	}
	return "slow"
}
`
	fs := flagParams(parse(t, "p.go", src), nil)
	require.Len(t, fs, 3)
	for i, name := range []string{"strict", "done", "fast"} {
		assert.Contains(t, fs[i].Message, "parameter "+name)
	}
}

func TestCommentedCode(t *testing.T) {
	src := `package p

// Run starts the loop. Example:
//
//	r.Run(ctx)
func Run() {
	// x := compute()
	// if x > 0 {
	//     println(x)
	// }
	println()
	// TODO(sam): handle errors
	// Note: retries are capped.
	// The fast path looks like:
	//     return doThing(a, b)
	println()
	// TODO: remove after the migration
	// cache.Flush() // enable for debugging
	return // found (x == nil)
}

// var cache = map[string]int{}
`
	fs := commentedCode(parse(t, "p.go", src), nil)
	require.Len(t, fs, 3, "prose with an example in it is not commented-out code")
	assert.Equal(t, []int{7, 18, 22}, []int{fs[0].Line, fs[1].Line, fs[2].Line})
	assert.Equal(t, 4, fs[0].Value)
	assert.Equal(t, 10, fs[0].EndLine)
	assert.Equal(t, "Run", fs[1].Func)
}

func TestCommentedCodeSkipsIDEDirectives(t *testing.T) {
	src := "package p\n\n// language=groovy\nconst script = `x`\n\n//noinspection GoUnusedConst\nconst y = 1\n"
	assert.Empty(t, commentedCode(parse(t, "p.go", src), nil))
}

func TestCommentedCodeSkipsCgoPreamble(t *testing.T) {
	src := "package p\n\n// #include <stdio.h>\n// int add(int a, int b) { return a + b; }\nimport \"C\"\n"
	assert.Empty(t, commentedCode(parse(t, "p.go", src), nil))
}

func TestRestatedDocs(t *testing.T) {
	src := `package p

// GetName gets the name.
func GetName() string { return "" }

// NewServer creates a new server.
func NewServer() {}

// Server holds the server.
type Server struct{}

// Run starts the poller and blocks until ctx is done.
func Run() {}

// (*Server).Close closes it.
func (s *Server) Close() {}
`
	fs := restatedDocs(parse(t, "p.go", src), nil)
	var names []string
	for _, f := range fs {
		names = append(names, f.Func)
	}
	assert.Equal(t, []string{"GetName", "NewServer", "Server", "(*Server).Close"}, names)
}

func TestCommentDensity(t *testing.T) {
	cfg := defaults(t)
	cfg.Rules.CommentDensity.MaxComments = 2
	src := "package p\n\n// Doc lines do not count.\n// Neither does this one.\nfunc F() {\n\t// one\n\tprintln()\n\t// two\n\t/* three\n\t   four */\n}\n"
	fs := commentDensity(parse(t, "p.go", src), &cfg.Rules.CommentDensity)
	require.Len(t, fs, 1)
	assert.Equal(t, 4, fs[0].Value)
}

func TestCohesion(t *testing.T) {
	a := `package p

type Store struct {
	db    string
	cache map[string]int
	log   []string
	mail  string
}

func (s *Store) Get(k string) int {
	v := s.cache[k]
	return v + len(s.db)
}

func (s *Store) Put(k string) {
	s.cache[k] = 1
	s.flush()
}

func (s *Store) flush() {
	s.db = ""
	s.cache = nil
}

func (s *Store) Mail() string { return s.mail }
`
	b := `package p

func (s *Store) Notify() {
	s.mail = "x"
	s.record()
}

func (s *Store) record() {
	s.log = append(s.log, s.mail)
	println(len(s.log))
}
`
	cfg := defaults(t)
	files := []*source.File{parse(t, "p/a.go", a), parse(t, "p/b.go", b)}
	fs := Cohesion(files, &cfg.Rules.Cohesion)
	require.Len(t, fs, 1)
	assert.Equal(t, "Store", fs[0].Func)
	assert.Equal(t, "p/a.go", fs[0].File)
	assert.Equal(t, 2, fs[0].Value)
	assert.Contains(t, fs[0].Message, "{Get Put flush} {Notify record}", "the one-line getter Mail does not count")

	cfg.Rules.Cohesion.MinMethods = 6
	assert.Empty(t, Cohesion(files, &cfg.Rules.Cohesion), "small types are skipped")
}

func TestNamedResults(t *testing.T) {
	cfg := defaults(t)
	src := `package p

func ArchiveDigests(archivePath string) (config, manifest string) {
	c, m := read(archivePath)
	return c, m
}

func Safe() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = nil
		}
	}()
	return nil
}

func AddIf(x, y int) (r int, v bool) {
	r = x + y
	if r == 0 {
		v = false
	}
	return r, v
}

func Bare() (n int) {
	return
}

func Addr() (err error) {
	p := &err
	_ = p
	return nil
}
`
	fs := namedResults(parse(t, "p.go", src), &cfg.Rules.NamedResults)
	assert.Equal(t, []string{
		"named results (r, v) used as local variables: assigned in the body; declare locals and return the values explicitly",
		"named results (n) used as local variables: naked return; declare locals and return the values explicitly",
		"named results (err) used as local variables: address taken; declare locals and return the values explicitly",
	}, messages(fs), "names that only document the values and are returned explicitly are fine, whatever their number; a deferred recover that sets err keeps its name; assignments, a naked return and an address are the local-variable use")
}

// TestNamedResultsBlankName: a blank result name ("_") is no variable. A
// (_ T, err error) with err set in a deferred close must not be reported
// "assigned in the body" for the "_" of "if _, e := f(); ..." in its body.
func TestNamedResultsBlankName(t *testing.T) {
	cfg := defaults(t)
	src := `package p

func Spool() (_ int, err error) {
	defer func() { err = join(err, closeIt()) }()
	if _, e := seek(); e != nil {
		return 0, e
	}
	_ = 1
	return 1, nil
}

func Body() (_ int, err error) {
	_, err = seek()
	return 0, err
}

func Bare() (_ int, err error) {
	return
}
`
	fs := namedResults(parse(t, "p.go", src), &cfg.Rules.NamedResults)
	assert.Equal(t, []string{
		"named results (_, err) used as local variables: assigned in the body; declare locals and return the values explicitly",
		"named results (_, err) used as local variables: naked return; declare locals and return the values explicitly",
	}, messages(fs), "a deferred close that sets err is allowed and a blank in the body is no result; a body assignment to err and a naked return still count")
	assert.Equal(t, 1, fs[0].Value, "the blank on the left of the body assignment is not counted")
}

func TestNamedResultsSuppression(t *testing.T) {
	cfg := defaults(t)
	src := `package p

// codequality: allow namedresults recovers panics in Allowed, and err documents the close
func Allowed() (err error) {
	err = do()
	return err
}

// codequality: allow namedresults
func BareAllow() (err error) {
	err = do()
	return err
}
`
	fs := namedResults(parse(t, "p.go", src), &cfg.Rules.NamedResults)
	assert.Equal(t, []string{
		"named results (err) used as local variables: assigned in the body; declare locals and return the values explicitly",
	}, messages(fs), "the inline suppression needs a non-empty reason; a bare directive is not one")
}

func TestNamedResultsExcludesParsing(t *testing.T) {
	src := "package parsing\n\nfunc One() (n int) {\n\tn = 1\n\treturn n\n}\n"
	cfg := loadYAML(t, "rules:\n  namedresults:\n    exclude: ['^src/go/parsing/']\n")
	assert.Empty(t, namedResultsFindings(New(cfg).File(parse(t, "src/go/parsing/x.go", src))), "the parsing package is exempt")
	assert.Len(t, namedResultsFindings(New(cfg).File(parse(t, "src/go/other/x.go", src))), 1)
}

func namedResultsFindings(fs []model.Finding) []model.Finding {
	var out []model.Finding
	for _, f := range fs {
		if f.Rule == model.RuleNamedResults {
			out = append(out, f)
		}
	}
	return out
}

func TestPassthrough(t *testing.T) {
	src := `package p

import "context"

type Store interface {
	Get(ctx context.Context, id string) (string, error)
	Put(ctx context.Context, id, v string) error
	Delete(ctx context.Context, id string) error
}

type Service struct{ store Store }

func (s *Service) Get(ctx context.Context, id string) (string, error) { return s.store.Get(ctx, id) }

func (s *Service) Put(ctx context.Context, id, v string) error { return s.store.Put(ctx, id, v) }

func (s *Service) Delete(ctx context.Context, id string) error { return s.store.Delete(ctx, id) }

func (s *Service) Rename(ctx context.Context, id, to string) error { return s.store.Put(ctx, to, id) }

type Conn struct{ c Store }

func (c *Conn) Delete(ctx context.Context, id string) error { return c.c.Delete(ctx, id) }
`
	cfg := defaults(t)
	fs := Passthrough([]*source.File{parse(t, "p/p.go", src)}, &cfg.Rules.Passthrough)
	require.Len(t, fs, 1, "a single delegating method is not a layer")
	assert.Equal(t, "Service", fs[0].Func)
	assert.Equal(t, "3 of Service's 4 methods only forward to its store field; use store directly instead of the layer", fs[0].Message)
}
