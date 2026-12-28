# Rules reference

`code-quality` ranks code-quality debt by package and function, for a whole
repository or one subtree, and ratchets it so changes can't add to it. This
page lists what each subcommand checks and how findings are priced. The
[README](../README.md) covers installing and running it.

Every subcommand shares the report and ratchet flags (`--repo`, `--base`,
`--baseline`, `--write-baseline`, `--config`, `--profile`, `--json`, `--md`,
`--top`, `--fail`). The report shows a headline, counts per rule, the
packages with the most offending functions, and the worst functions per rule
(`--top N` rows). The last line is `CODEQUALITY REPORT|PASS|FAIL|ERROR ...`
and ends with `revision=<commit of the binary>` (see the [README](../README.md));
the exit status is 0, 0, 1 or 2. Report-only rules are listed but never
fail a run.

## Ratchet

Legacy debt is a backlog, not a build failure. Two ways to fail only on new
debt:

```bash
code-quality --base main go                      # new or worse since the merge base with main
code-quality --write-baseline q-base.json go     # save today's findings
code-quality --baseline q-base.json go           # later: compare against them
```

Findings are grouped by rule, file and function. A group fails when it is
new, its worst value went up, or it has more findings than before. With
`--base`, the base side is the same file at the merge base (committed,
uncommitted and untracked changes all count), and only findings on added
lines can fail. Duplication and dead code have no base version, so in diff
mode any clone or dead function on an added line counts as new. Moving a
function to another file makes it look new.

## Settings

Settings are YAML. Unset keys keep the built-in defaults. Every rule takes
`enabled`, `tests` (also check test files), `exclude` (path regexps) and
`report-only` (shown, never fails a run), plus `minutes` and `per-unit` for
the debt score. `report-only-tests` keeps a rule's findings in test files
from failing a run while the rest of its findings can.

Clean Code holds tests to the same standard as production code, so the size,
complexity, duplication and signature rules check test files too. Their
test findings are report-only for now (`report-only-tests: true`), so a team
can see its test debt before deciding to gate it. Top-level `exclude` and `skip-generated` (default on: files
marked `Code generated ... DO NOT EDIT`) apply to all rules. Unknown keys are
errors, so typos don't silently do nothing. See
[the default profile](../cmd/code-quality/profiles/default.yml) and
[a fuller example](../examples/go-vue-monorepo.codequality.yml).

## Strings that could be constants or enums

The `magicstrings` rule reports repeated literals within a source file and
literal alternatives in a single `switch`, `match` or shell `case`. Use a
named constant for a reused value or a type with named values for a closed
set of states or modes. Review the findings in context before grouping
values that happen to have the same spelling.

- **Go** uses [goconst](https://github.com/jgautheron/goconst) for repeated
  literal uses and mentions matching constants it finds in the file. A syntax
  check looks for two or more distinct string literals in a tagged switch.
- **JavaScript, TypeScript and Vue** use two checks of the runner's own. A
  string of ten or more characters that is more than a single word is
  reported when it repeats anywhere in a script, spaces around it aside;
  module paths, property keys, `obj['key']`, JSX attribute values, types,
  directives and `application/json` don't count. Short tokens such as `draft`
  or `in-progress` are reported where they are used as values, as are distinct
  string cases in a switch and repeated strings in supported Vue template
  expressions. JSX and TSX are included. Enum members and `UPPER_CASE`
  constants name a string, so they don't count.
- **Java** takes string literals and switch labels from the helper, leaving
  out annotation values and `static final` declarations.
- **Python** uses [Ruff PLR2004](https://docs.astral.sh/ruff/rules/magic-value-comparison/)
  for string comparisons and the embedded Python AST helper for repeated
  literals and distinct string patterns in a match. The helper skips docstrings,
  annotations and direct assignments to uppercase names. Wemake's
  [WPS226](https://wemake-python-styleguide.readthedocs.io/en/stable/pages/usage/violations/complexity.html#overusedstringviolation)
  also catches repetition. The embedded check keeps this capability in the
  existing Ruff and Python toolchain.
- **Bash and sh** use the existing [mvdan/sh parser](https://github.com/mvdan/sh)
  for static strings in arguments, assignments, string tests and case arms.
  The rule skips expansions and unquoted glob patterns, and recommends named
  `readonly` variables. [ShellCheck's check list](https://www.shellcheck.net/wiki/)
  covers shell correctness. Sonar's [shell S1192](https://community.sonarsource.com/t/shell-s1192-reports-bracket-conditional-syntax-as-a-repeated-string/191374)
  runs through SonarScanner.
- **Message catalogues** hold user-facing text. The `i18n` checker already
  reports duplicate catalogue text through `msgid`.

By default, the rule is report-only, skips tests and reports a repeated
literal at its third occurrence. Change `min-occurrences` to use a different
threshold of at least two. String comparisons in Python and branch
alternatives have their own criteria. `allow` lists exact string values to
accept. Set `report-only: false` where you want the rule to gate new or worse
findings. This example applies to Go. Use the same settings independently
under `shell.rules`, `frontend.rules`, or `python.rules`.

```yaml
rules:
  magicstrings:
    report-only: false
    min-occurrences: 3
    allow: ['application/json']
```

## Go: `code-quality go`

```bash
code-quality go                     # the whole repository (or the working directory's subtree)
code-quality go internal/api/...    # one subtree
code-quality go --deadcode          # also unreachable functions (slower)
```

| Rule | Flags | Default |
|---|---|---|
| `gocognit` | cognitive complexity | > 15 |
| `gocyclo` | cyclomatic complexity | > 15, report only |
| `funlen` | long functions | > 40 statements or > 60 lines, comment lines not counted |
| `nestif` | nested `if` chains | >= 4, tests included |
| `dupl` | token clones across files | >= 80 tokens, tests report-only |
| `cohesion` | struct types whose methods form unrelated groups (LCOM4; one-statement methods and methods that use no fields are left out) | types with 4+ such methods, report only |
| `passthrough` | struct types whose methods mostly just forward to one field | 3+ methods and 75% of them |
| `earlyreturn` | `else` after `return`/`continue`/`break`, or an `else` that should be an early return | on |
| `signature` | parameters, results (a final `error` is not counted: it is error handling), `context.Context` position; the message points to a method on the type that owns the data, a type that already models it, or a split, never a struct that only bundles one call's arguments; `constructors` (a name regexp, e.g. `'^(New\|new\|Provide\|provide)[A-Z]'` for NewX and ProvideX constructors) exempts constructors (no receiver, returns a value) from the parameter limit, for constructor-based dependency injection | > 3, > 2, first; no constructors |
| `namedresults` | named results used as local variables: assigned in the body, address taken, or a naked return | on; a deferred closure that sets a named result (recover, close) and names returned explicitly are fine |
| `flagparam` | `bool` parameters an `if` or `for` condition, a `switch` tag or a `case` tests | on |
| `commentedcode` | comment groups that are only Go code | on, tests included |
| `testassert` | `t.Error/Errorf/Fatal/Fatalf` in tests | use testify |
| `imports` | denied imports outside allowed paths (`rules.imports.deny`) | none by default |
| `init` | risky operations during package initialization, including goroutine starts, process exits, flag parsing, environment access, and filesystem or network calls | report only, tests included |
| `setter` | `SetXxx` storing a dependency | use the constructor |
| `funcfields` | function fields in `*Deps` structs | use small interfaces |
| `restatedoc` | doc comments that only restate the name | report only |
| `commentdensity` | comment lines inside one function body | > 6, report only |
| `stepdown` | a function or method defined above the first function in its file that calls it (Clean Code's stepdown rule); recursion is left out, and a method counts calls through its receiver | report only |
| `mnd` | magic numbers: golangci-lint's `mnd` (go-mnd v2.5.1) with its defaults: arguments, assignments, cases, conditions, operations and returns; 0 and 1, `time.Date` and `strconv` arguments, and tests are left out | report only |
| `swallowed` | an `if err != nil` block that is empty, only continues, or returns `nil` from a function that returns an error | report only |
| `condition` | more `&&` and `||` in one `if`, `for`, `switch` or `case` condition than `max-operators` (Clean Code: encapsulate conditionals) | > 3, report only |
| `negation` | `if !x { ... } else { ... }` (swap the branches), and negating a negative name such as `!notReady`, `!noCache`, `!disabled` | report only |
| `filesize` | lines of code in a file, blank and comment-only lines left out | > 500, report only |
| `typesize` | methods of one type across its package | > 20, report only |
| `noisecomment` | banners (`// ===== x =====`), comments on a closing brace or `// end if`, and change-log or author lines. A short title such as `// Service` above a type's methods, and tool directives, are fine | report only |
| `deadcode` | functions no `main` can reach | off; `--deadcode` turns it on |

The gocognit, gocyclo, nestif and dupl numbers match golangci-lint v1.64.8,
which uses the same libraries. funlen matches it with comment lines not
counted (v1.64 inverts its `ignore-comments` flag).

`init` reports each `go` statement and selected direct standard-library calls
inside package-level `func init()` declarations. Examples include `log.Fatal`,
`os.Exit`, `flag.Parse`, `os.Getenv`, `os.ReadFile`, and `net.Dial`.
It follows import aliases and checks immediately invoked and deferred
function literals. Simple registration such as `sql.Register`,
`image.RegisterFormat`, and `flag.StringVar` is fine. Move fallible work to
an explicit startup function so the caller can provide inputs and handle
errors. Calls through named helpers, function values, and arbitrary methods
are outside the rule's scope.

`namedresults` is the one rule with an inline suppression: a line comment
`// codequality: allow namedresults <reason>` in the comment group directly
above the function keeps the finding off, the reason not empty. Use it only
where the checker cannot see the benefit, such as a named result a caller's
defer needs.

An import rule, for example keeping a CLI library inside `cmd/`:

```yaml
rules:
  imports:
    deny:
      - pkg: github.com/spf13/cobra
        allow-in: ['(^|/)cmd/']
        reason: CLI code lives only in cmd/<command>
      - pkg: github.com/pkg/errors # no allow-in: denied everywhere
        reason: use fmt.Errorf with %w and the standard errors package
```

A `pkg` also covers its subpackages. With `--base`, only imports the change
adds fail, so a repository can move off a package gradually.

## Front end: `code-quality web`

```bash
code-quality web                    # every project in frontend.projects
code-quality web web/admin          # one subtree
code-quality web --deadcode         # also unused files, exports, dependencies (knip)
```

Set `frontend.projects` to the npm project directories to check. ESLint (with
typescript-eslint and eslint-plugin-vue), jscpd and
knip load from each project's own `node_modules`, so install them there as
devDependencies and run `npm install` first; `node` must be on PATH. The
ESLint config is built in memory by a runner embedded in the binary, so
nothing is written into the project and its own lint config is untouched.

Concepts shared with Go keep the Go rule names, limits and prices, so
front-end and Go debt are on one scale. Where no published rule follows the Go
definition, the runner has its own:

- `gocognit` is cognitive complexity from its published definition
  (SonarSource, G. Ann Campbell): `if`, `?:`, `switch`, loops and `catch` add 1
  plus their nesting depth; `else`, `else if` and `break` or `continue` to a
  label add 1; each run of like `&&` or `||` adds 1, default values
  (`a || {}`) included as in Go, and `??` not. As in Go, a function inside
  another counts into it, its body one level deeper, and is not reported
  itself: a callback's `if` adds to the function that passes the callback, and
  a `describe` block adds up its tests. A Pinia setup store is the exception,
  as for its other body measures: the functions in it are each scored. Code
  outside functions is not scored.
- `commentedcode` reports a `/* */` comment, or `//` comments on adjacent
  lines, that parses as code, with or without semicolons. It passes over doc
  comments (`/** */`), braces alone, labelled notes (`TODO: ...`), bare jumps
  and names, and sentences that quote code.
- `earlyreturn` is Go's rule: `else` after `return`, `throw`, `continue` or
  `break`, and an `else` that leaves while the `if` branch carries on
  (invert it).
- `flagparam` takes a parameter as boolean from its TypeScript type, a
  `true`/`false` default or a JSDoc `@param {boolean}`, and counts tests of
  `if`, `?:`, loops, `switch` and `case`.

| Rule | Flags | Default |
|---|---|---|
| `gocognit`, `gocyclo`, `funlen`, `nestif`, `signature`, `earlyreturn`, `flagparam`, `commentedcode`, `dupl`, `restatedoc`, `commentdensity` | as for Go (`nestif` is block depth; `dupl` uses jscpd) | as for Go |
| `stepdown` | as for Go, per module, function (a composable, a setup store) and class: declared functions, `const` functions and methods called through `this`. A `const` function the scope's own code runs before the caller ends stays put; declarations are hoisted | report only |
| `mnd` | typescript-eslint `no-magic-numbers`: 0, 1 and -1, declarations, defaults, enums, numeric types, readonly class properties and array indexes are fine | report only |
| `swallowed` | a `catch` block that is empty or only continues, and an empty `.catch()` handler | report only |
| `condition`, `negation`, `noisecomment` | as for Go, with `&&` and `||` (not `??`) | report only |
| `filesize` | ESLint `max-lines` without blank and comment lines; `.vue` files use `componentsize` | > 500, report only |
| `typesize` | methods of one class | > 20, report only |
| `noany` | explicit `any` | on |
| `naming` | camelCase values and functions, PascalCase types (properties are free) | on |
| `apistyle` | Options API or `defineComponent` instead of `<script setup>`, once per component | on |
| `blocklang` | `<script>`, `<template>` and `<style>` languages (`script`, `template`, `style` settings; empty means any) | `<script lang="ts">` |
| `scopedstyle` | `<style>` without `scoped` | report only |
| `filename` | not kebab-case; `use-x.ts` not exporting `useX`; `x-store.ts` without `defineStore` | on |
| `props` | props per component | > 8 |
| `templatesize` | template lines (blank and comment lines not counted) | > 120 |
| `templatedepth` | template nesting depth (Pug templates) | > 10 |
| `templateclones` | the same markup subtree in several places, a child component or `v-for` candidate (Pug templates) | >= 8 lines |
| `componentsize` | lines in a `.vue` file | > 200, report only |
| `emits` | event names not in past tense (`saved`, `closed`) | off |
| `viewlayout` | `<script setup>` sections out of `frontend.layout` order | off until a layout is set |
| `deadcode` | unused files, exports, types and dependencies (knip) | `--deadcode`, report only |

**Project rules.** A project adds ESLint rules of its own under
`frontend.project-rules`, keyed by `<namespace>/<rule>` in lower case. The
runner imports each module, relative to the front-end project, into its
in-memory config under that namespace (`acme/style-tokens` is rule
`style-tokens` of plugin `acme`); the module's default export is the rule,
an object with `create`. Write it as JavaScript (`.mjs` or `.js`), or as
TypeScript only where the installed Node strips types. Its findings join the
report and the ratchet like the built-in rules: a new or worse finding
fails, and with `--base` or `--baseline` today's count is grandfathered.

Project rules also read `.tsx` and `.jsx` files (a SolidJS or React UI),
parsed by typescript-eslint with JSX on. The built-in rules leave those files
alone: they are written for Vue components and TypeScript modules. A rule's
`files` globs, relative to the front-end project, limit it to the files they
match; without them it reads every front-end file.

```yaml
frontend:
  projects: [ui/web]
  project-rules:
    acme/style-tokens:
      module: eslint-rules/style-tokens.mjs   # relative to ui/web
      options: [{ strict: true }]              # what follows the severity in an ESLint rule entry
      exclude: ['^ui/web/src/styled-system/']
      files: ['src/**/*.{ts,tsx}']             # optional; relative to ui/web
      # enabled: false, report-only: true, tests: true, report-only-tests: true, minutes: 5 (the default)
```

The namespaces `q`, `vue`, `ts` and `core` are the runner's own.
A missing module is an error, never a skip.

Exemption comments take the rule's name with `-` (or `/`) between namespace
and rule:

| Scope | Comment |
|---|---|
| Line | `// acme-style-tokens-exempt: <reason>` at the end of the line, or alone on the line before |
| File | `/* acme-style-tokens-exempt-file: <reason> */` anywhere in the file |

An exempted finding moves to the rule `<name>:exempt` (`acme/style-tokens:exempt`),
which is report-only: it is counted and listed, with its reason, and never
fails a run or makes the rule's own ratchet group worse. The notes give each
rule's exempt count. An exemption whose reason is missing or shorter than 12
characters exempts nothing and is a finding of the rule itself
(`bad exemption: ...`). Exemptions are read from script comments, so a
`.vue` template takes none.

**View layout.** Each `<script setup>` statement is sorted into a section:
imports, types, props (the `define*` macros), composables, state, computed,
watchers, functions, lifecycle, expose. Until `frontend.layout` names an
order, the report's notes show the consensus order across the components and
the most common orders, so you can pick one.

## Shell scripts: `code-quality bash`

```bash
code-quality bash                   # every script in the repository
code-quality bash scripts           # one subtree
```

`sh` and `shell` are aliases. Scripts are files ending in `.sh`, `.bash` or
`.bats`, or with a bash or sh shebang. Existing tools do what they already do
well, and the checker adds only what no maintained tool offers for bash:

- **ShellCheck** finds bugs (quoting, word splitting, masked exit codes). It
  must be on PATH (`brew install shellcheck`, `apt install shellcheck`).
- **shfmt's printer** checks formatting in-process, so no shfmt binary is
  needed to check; fix with `shfmt -w` and the flags the finding prints.
- **jscpd** finds duplicated blocks. It is taken from a front-end project's
  `node_modules`, else the tool's own (`make tools`), else PATH.
- **Its own rules** run on the syntax tree of
  [mvdan.cc/sh](https://github.com/mvdan/sh): size, nesting and complexity.

A missing ShellCheck or jscpd is an error, not a silent skip; disable the
rule to run without it.

| Rule | Flags | Default |
|---|---|---|
| `gocognit` | cognitive complexity per function (SonarSource's definition, as for Go) | > 15 |
| `funlen` | statements, then non-comment lines per function | 40 / 60 |
| `nestif` | nesting depth of `if`, loops and `case` | >= 4 |
| `toplevel` | statements outside functions | > 15, report only |
| `earlyreturn` | `else` or `elif` after a branch ending in `exit`, `return`, `continue` or `break` | on |
| `signature` | the highest positional parameter a function reads (`$4`, `${4:-x}`); `$@`, `$#` and the script's own arguments don't count | > 3 |
| `flagparam` | a positional parameter, or a local copied from one, compared with `true`/`false` or run as a command (`if "$dry_run"`) | on |
| `restatedoc` | a comment directly above a function that only restates its name | report only |
| `stepdown` | a function defined above the first function or bats test that runs it; one the top level runs before that caller ends stays put, since bash needs it defined first | report only |
| `mnd` | numbers other than 0 and 1 compared in `[[ ]]`, `[ ]`, `test` and `(( ))`, as ruff's PLR2004 | report only |
| `condition` | more `&&` and `||` in one `if`, `elif` or `while` condition (between commands and inside `[[ ]]`) than `max-operators` | > 3, report only |
| `negation` | `if ! cmd` or `if [[ ! x ]]` with an `else` | report only |
| `filesize` | lines of code in a script, blank and comment-only lines left out | > 500, report only |
| `noisecomment` | as for Go | report only |

Bash has no exceptions to swallow (`|| true` is how `set -e` scripts accept
an expected failure) and no classes, so `swallowed` and `typesize` do not
apply.
| `dupl` | duplicated blocks (jscpd) | 50 tokens |
| `commentedcode` | comment blocks that parse as shell code | on |
| `commentdensity` | comment lines inside a function body | > 6, report only |
| `shellcheck` | ShellCheck findings at `shell.shellcheck.severity` and above | info, without SC1091 |
| `shfmt` | lines that differ from shfmt with `shell.shfmt` | `-i 2 -bn -ci` |
| `parse` | scripts `bash -n` rejects | on |
| `unanalyzed` | scripts bash accepts but the parser cannot read | report only |

**Complexity.** `if`, loops and `case` add 1 plus their nesting level; `elif`
and `else` add 1; each run of like `&&`/`||` operators adds 1; pipes add
nothing. A guard (`cmd || exit 1`, `cmd || return`, `cmd || die "..."`, or
`cmd || { echo ... >&2; exit 1; }`) adds nothing: it is the shell's early
return. `shell.guards` lists the commands that end a guard.

**Ratchet.** The per-function rules compare each changed script with its
merge-base version, as for Go. ShellCheck and duplication have no base, so
their findings on changed lines count as new.

## Python: `code-quality python`

```bash
code-quality python                 # every uv project in python.projects (default: the root)
code-quality python src/app         # one subtree
code-quality python --deadcode      # also unused functions, classes, unreachable code (vulture)
```

`py` is an alias. Each entry in `python.projects` (default `[.]`) must be a
uv project: a `pyproject.toml` with `project.requires-python`, and a synced
virtual environment (`.venv`, or `$UV_PROJECT_ENVIRONMENT`). Every tool
comes from that environment, at the versions `uv.lock` pins; code-quality
never uses `uv run`, `uvx` or a tool on PATH. Add them once per project:

```bash
uv add --dev ruff complexipy jscpd     # plus vulture for --deadcode
```

A missing tool is an error that names this command. jscpd alone may also
come from a front-end project, code-quality's own (`make tools`) or PATH.

How the work is split:

- **The project's own interpreter** runs a small embedded helper (standard
  library `ast` and `tokenize`, with `python -I`) that measures what no
  maintained tool computes the way the Go rules do: function length,
  cyclomatic complexity, nested ifs, signatures, flag parameters, comment
  density, docstrings, class cohesion, pass-through classes, setters,
  imports, and files it cannot parse. Its parser is exactly the project's
  Python version.
- **complexipy** computes cognitive complexity (SonarSource's definition,
  as gocognit does for Go).
- **ruff** (run with `--isolated` and code-quality's own `--select`, so the
  project's ruff settings cannot change the verdict) finds else after
  return (RET505-508), commented-out code (ERA001) and unittest-style
  assertions (PT009, PT027).
- **jscpd** finds duplicated blocks; **vulture** finds unused code with
  `--deadcode`.

| Rule | Flags | Default |
|---|---|---|
| `gocognit` | cognitive complexity (complexipy); nested functions count toward the outer one | > 15 |
| `gocyclo` | 1 + each if, elif, conditional expression, loop, except, comprehension clause, non-wildcard `case`, and extra `and`/`or` operand | > 15, report only |
| `funlen` | statements (each statement plus the ones nested in it; elif, else, except and case bodies count), then lines from `def` to the end without comment-only and docstring lines | > 40 statements or > 60 lines |
| `nestif` | per outermost `if`: a nested `if` adds its if-depth, `elif` and `else` add 1 (loops, `with` and `try` don't nest) | >= 4, tests included |
| `dupl` | token clones across files (jscpd) | >= 80 tokens, tests report-only |
| `signature` | parameters (without `self`/`cls`; `*args`, `**kwargs` and keyword-only ones count) and results (a fixed `tuple[...]` annotation, else the widest `return a, b, ...`); `@overload`/`@override` exempt | > 3, > 2 |
| `flagparam` | bool parameters (annotated `bool` or defaulting to `True`/`False`) used in an `if`, `while` or conditional-expression test | on |
| `earlyreturn` | `else` after `return`, `raise`, `continue` or `break` (ruff RET505-508) | on |
| `commentedcode` | commented-out code (ruff ERA001), consecutive lines as one finding; `allow` regexps skip tool directives | on, tests included |
| `commentdensity` | comment-only lines inside a function body | > 6, report only |
| `restatedoc` | docstrings that only restate the name | report only |
| `stepdown` | a module function defined above the first function or class that uses it, or a method above the first method that reaches it through `self`, `cls` or the class; one that module or class code (decorators, defaults, `if __name__ == ...`) runs before that caller ends stays put | report only |
| `mnd` | magic values in comparisons (ruff PLR2004) | report only |
| `swallowed` | `except: pass`, `except: continue` and blind `except Exception` that neither re-raises nor logs (ruff S110, S112, BLE001) | report only |
| `condition` | more `and` and `or` in one `if`, `while`, conditional expression or comprehension test than `max-operators` | > 3, report only |
| `negation` | `if not x: ... else: ...` (not an `elif`), `a if not x else b`, and `not` on a negative name such as `no_cache` | report only |
| `filesize` | lines of code in a file, blank and comment-only lines left out | > 500, report only |
| `typesize` | methods of a class, dunders left out | > 20, report only |
| `noisecomment` | as for Go | report only |
| `cohesion` | classes whose methods form unrelated groups (LCOM4; dunders, static/class methods and one-statement methods left out) | 4+ stateful methods, report only |
| `passthrough` | classes whose methods mostly just `return self.<field>.<same name>(<same args>)` | 3+ methods and 75% of them |
| `setter` | `set_<x>` methods storing a `Callable` or a dependency-typed parameter on `self` | use the constructor |
| `testassert` | `self.assert*` and `assertRaises` in test files (ruff PT009, PT027) | use plain `assert` |
| `imports` | denied imports outside allowed paths (`python.rules.imports.deny`, module names; relative imports resolved) | none by default |
| `deadcode` | unused functions, methods, classes and unreachable code (vulture, 60% confidence) | `--deadcode`, report only |
| `parse` | files the project's Python cannot parse | on |

Settings live in the `python:` block (`projects`, `exclude`, `tests`, and
`rules` with the names above). Test files default to `tests/`, `test/`,
`test_*.py`, `*_test.py` and `conftest.py`. The ratchet works as for Go:
with `--base`, the base version of each changed file is checked with the
head's tools, so a tool upgrade in `uv.lock` cannot make untouched code fail.

## Java: `code-quality java`

```bash
code-quality java                   # every .java file in the repository
code-quality java core/src          # one subtree
code-quality java --deadcode        # also unused private methods
```

No build or classpath is needed, so Maven, Gradle, Bazel and plain sources all
work. It needs a JDK 17 or newer (`$JAVA_HOME`, else PATH) and PMD 7 (`make
java-tools` installs a pinned, checksum-verified copy; else `pmd` on PATH). A
missing tool is an error.

How the work is split:

- **The JDK's own parser** runs a small embedded helper that measures what no
  maintained tool computes the way the Go rules do.
- **PMD** computes cognitive complexity and finds unused private methods, with
  code-quality's own ruleset: a project's rulesets play no part, and `NOPMD`
  and `@SuppressWarnings` hide nothing.
- **CPD** (part of PMD) finds duplicated blocks, ignoring comments and imports;
  `CPD-OFF` is ignored too.

Every `.java` file is checked, except build output next to a build file
(`target/` by a `pom.xml`, `build/` and `out/` by a Gradle file) and generated
files (`skip-generated`: a header saying `DO NOT EDIT`, `Code generated` or
`Autogenerated`, or a `@Generated` type). Test files are `src/*Test*/`, `test/`,
`tests/`, `*Test.java`, `*Tests.java`, `*TestCase.java` and `*IT.java`.

A function is a method or constructor of a named type (`Outer.Inner.method`,
`Type.Type`), a static or instance initializer (`Type.static`, `Type.init`), a
method of an anonymous class held by a field (`Type.field.method`), or a block
lambda a field holds (`Type.field`). Lambdas and classes declared inside a
function count toward it.

| Rule | Flags | Default |
|---|---|---|
| `gocognit` | cognitive complexity (PMD) | > 15 |
| `gocyclo` | 1 + each if, loop, non-default case, catch, ternary, `&&` and `\|\|` | > 15, report only |
| `funlen` | statements, counted as for Go, then lines without comment-only lines | > 40 statements or > 60 lines |
| `nestif` | the nestif score; loops and `try` do not nest | >= 4, tests included |
| `dupl` | duplicated blocks (CPD) | >= 80 tokens, tests report-only |
| `signature` | parameters; `@Override` methods and record headers are exempt, and `constructors` (a class-name regexp) frees those classes' constructors | > 3 |
| `flagparam` | `boolean` parameters tested by an if, loop, ternary or switch; `@Override` exempt | on |
| `earlyreturn` | as for Go; `throw` and `System.exit` leave too | on |
| `cohesion` | LCOM4 over instance fields and calls to the class's own methods | 4+ stateful methods, report only |
| `passthrough` | methods that only forward their parameters to the same method of one field; a field of one of the class's own supertypes (a decorator) is exempt | 3+ methods and 75% of them |
| `setter` | `setX` storing a dependency (by type name, or a functional interface), and `@Autowired`, `@Inject` or `@Resource` on a field | use the constructor |
| `funcfields` | functional-interface fields in `*Deps` types | on |
| `init` | static initializers and static values that exit, read the environment, start threads or processes, or open files or sockets | report only |
| `swallowed` | a catch block that is empty, only continues or only returns `null` | report only |
| `testassert` | in tests: `assert`, `if (...) fail(...)`, and assertions with a more precise form (`assertTrue(a.equals(b))`) | on |
| `imports` | denied packages or classes outside allowed paths, static imports included | none by default |
| `commentedcode` | comment blocks that parse as Java | on, tests included |
| `commentdensity`, `restatedoc`, `noisecomment` | as for Go; `restatedoc` reads Javadoc | report only |
| `condition`, `negation`, `mnd`, `magicstrings`, `stepdown` | as for Go; annotation values and `static final` declarations are named already | report only |
| `filesize`, `typesize` | lines of code; methods of a type, constructors not counted | > 500, > 20, report only |
| `deadcode` | unused private methods (PMD) | `--deadcode`, report only |
| `parse` | files the JDK cannot parse | on |

Settings live in the `java:` block (`exclude`, `tests`, `release` for the
language level, default the JDK's, and `rules` with the names above). Go's
`namedresults` has no Java counterpart. The ratchet works as for Go, and a
renamed class keeps its old findings; duplication and dead code have no base,
so a moved file's existing clones count as new.

## Rust · `code-quality rust`

```bash
make rust-tools                                              # in the code-quality checkout
make tools                                                   # shared jscpd for duplication
code-quality --repo ~/src/project --base origin/main rust
```

The Rust helper parses source directly, including standalone files and Cargo
workspaces. It reads editions from `Cargo.toml`, including editions inherited
from a workspace inside the repository. A Cargo package with no edition
declaration uses 2015. Loose sources are tried with 2024 and then older
editions. Set `rust.edition` to override detection. The helper analyzes written
source in all `cfg` branches and treats macro bodies and arguments as opaque
for structural metrics. jscpd also tokenizes written macro code for duplication.

Discovery checks regular `.rs` files outside hidden paths and `target/` beside
a Cargo manifest. It honors top-level `exclude` and `skip-generated`, as well as
`rust.exclude`. Integration tests are matched by `rust.tests`. Inline
`#[test]` items and regions whose `#[cfg(...)]` requires `test` receive test
policy even in production files. Each duplicate occurrence gets its own test
classification.

| Rule | Rust measurement | Default |
|---|---|---|
| `gocognit` | Nesting-weighted `if`, loops, `let … else`, `match` and guards. An `else if` or `else` costs one, as do logical operator runs, labeled jumps, and direct recursive calls. Ordinary `?` and `.await` add zero. | > 15 |
| `gocyclo` | 1 plus each `if`, loop, `let … else`, non-default or guarded match arm, match guard, logical operator, and `?`. | > 15, report only |
| `funlen` | Counts each `let`, expression statement, block tail expression, and match arm. Counts body lines between braces. Closures and async blocks contribute to their enclosing function. Nested named functions get their own findings. | > 40 statements or > 60 lines, excluding comment-only lines |
| `nestif` | Nested `if` and `if let` chains through their branch blocks. Loops and `match` start a separate chain. | >= 4 |
| `signature` | Parameters excluding the receiver. Trait implementations inherit their signatures. `constructors` can exempt matching function names. | > 3 |
| `flagparam` | A declared `bool` parameter branches in an `if`, `while`, or boolean match. | on |
| `earlyreturn` | An `else` can follow a standalone `if` as ordinary code when the preceding branch exits through `return`, `break`, or `continue`. | on |
| `dupl` | Exact token clones from jscpd 5. The checker neutralizes jscpd ignore markers on temporary copies. | >= 80 tokens |
| `imports` | Written `use`, `pub use`, and `extern crate` paths. Groups and aliases retain their original paths. Denied path prefixes match on `::` boundaries. | no denied paths |
| `filesize` | Lines containing code. | > 500, report only |
| `parse` | First parser diagnostic per invalid source file, with the edition used. | on |

Configure thresholds, prices, path exceptions, and test policy under
`rust.rules`. Complexity, length, duplication, signature, flag parameter,
and early-exit findings in tests are report-only where the shared defaults
set `report-only-tests`. The existing merge-base ratchet and saved baselines
also work when `check` discovers Rust alongside another language.

## Message catalogues: `code-quality i18n`

Set `i18n.catalog` to a flat `id: text` YAML map (for example
`locales/en.yml`).

| Rule | Flags | Default |
|---|---|---|
| `msgid` | message-ID convention | on, 4-word phrases, 5 minutes a finding |

A short phrase (1 to `i18n.rules.msgid.phrase-words` words, no
sentence-ending `.!?`, no `{ } % | < >`) must carry its own text as ID in
lowercase snake_case: "Getting started" is `getting_started`, "Yes" is `yes`,
not `answer_yes`. Full sentences get a descriptive ID that no tool can judge.
No two IDs may have the same text (trimmed, whitespace-collapsed,
case-insensitive): the finding names the ID to reuse. With `--base` only IDs
the change adds are judged.

`i18n.rules.msgid.keep-prefixes` (none by default) lists ID prefixes the
project looks up by building the key at runtime, such as `setting_` for a
settings page that reads `setting_` + the setting's name. Such IDs are
reserved for that code: the rule never flags one (not for its phrase ID and
not as a duplicate), never offers one as the ID to reuse, and does not count a
plain ID that shares its text as a duplicate.

## Debt score

Every finding in a failing rule is priced in minutes: the rule's `minutes`,
plus `per-unit` for each unit over its limit (each complexity point, line or
parameter over; each line of a clone, commented-out block or dead function).
Report-only rules cost nothing. The report gives the total debt, its density
(minutes per 1,000 lines) and a grade (A to E, bands in `score.grades`,
default 50, 125, 250, 500), ranks packages by debt, and in a ratchet run says
how much debt the change adds. The model follows SonarQube's technical-debt
idea: a steering and trend number, not a precise measure of readability. The
bands are set so golang.org/x/tools grades C.

## Speed

Everything except `deadcode` only parses, using all cores: about 0.6 s for
200k lines of Go on a laptop. `deadcode` type-checks each module, which
takes a few seconds more.

## LLM advice (optional, experimental)

`--llm` adds a language model's advice on what metrics cannot judge, as
report-only findings that never fail a run or add debt (Go, web, Python, Java
and bash; not i18n):

| Rule | Asks |
|---|---|
| `llm-reuse` | does the function re-implement a shared helper (`llm.index` paths)? |
| `llm-split` | for functions over a complexity or length limit: which jobs, and how to split them |
| `llm-naming` | names that mislead or hide intent |
| `llm-comments` | comments that only restate the code or have gone stale |
| `llm-layout` (web) | `<script setup>` order, once a layout is set |

Only some functions are sent: those the change touched (`--base`), those with
new or worse findings (`--baseline`), or the `llm.top` costliest ones in a
full report; tests never are. Calls go one at a time up to `llm.max-calls`,
answers are cached by content (prompt version, backend and model, code), and
a busy, failing or unreachable backend ends the slow path with a note instead
of failing the run. Providers and keys are in the README.
