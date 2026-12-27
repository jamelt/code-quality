# Measure Python with the project's own interpreter

Add `code-quality python` as a thin Go layer over four maintained tools and one embedded Python helper. ruff handles earlyreturn, testassert and commentedcode. complexipy handles gocognit, jscpd handles dupl, and vulture handles opt-in deadcode. A single stdlib-only helper script, run by the project's own `.venv/bin/python -I`, measures everything no maintained tool reproduces with Go's semantics: funlen, nestif, gocyclo, signature, flagparam, commentdensity, restatedoc, cohesion, passthrough, setter, imports and parse errors. This split follows from two research results. First, no Python tool counts funlen statements, nestif scores, returned-tuple arity, LCOM4, forwarding layers or dependency setters the way the Go rules do. Second, CPython's own `ast` and `tokenize` are the only parsers that exactly match the grammar of the Python version a project runs. The design keeps the Go binary pure: no cgo, and no tree-sitter grammar that lags Python 3.13 and 3.14 syntax. Every finding uses the Go rule name, limit and price, so a Python function at cognitive complexity 25 costs the same 30 minutes as a Go one. All tools are found only in the project's uv environment, never through `uv run` or PATH, and a missing tool stops the run with the exact `uv add --dev` command that fixes it. The ratchet needs no changes: findings carry the same rule, file and function key, and the base side of a `--diff` run reuses head's tools.

## ruff covers three rules; the measured rules need their own code

ruff is the obvious first tool. It is current (0.17.6, released 2026-11-19), and its rules for this job are all stable: ERA001, FBT001-003, RET505-508, PT009, PT027 and TID251-253 ([ruff rules](https://docs.astral.sh/ruff/rules/); [PyPI ruff](https://pypi.org/pypi/ruff/json)). Three of them match a Go rule closely. **RET505-508 is earlyreturn**: else after return, raise, continue or break ([ruff RET505](https://docs.astral.sh/ruff/rules/superfluous-else-return/)). **PT009 and PT027 are testassert**. They are the pytest counterpart of "use the assertion library": plain `assert` instead of `self.assert*`, and `pytest.raises` instead of `assertRaises`. **ERA001 is commentedcode**, with known noise. Issue #4845 lists prose and directives it wrongly flags, such as `# O(1)`, `# continue`, `# pragma: cover` and `# pyrefly: ignore`, and real code it misses, such as `# if foo:`. After reports of deleted comments, ruff made its fix manual-only ([ruff issue #4845](https://github.com/astral-sh/ruff/issues/4845)). Sonar's commented-code rule skips pragma-style comments by default with the pattern `(fmt|py\w+):.*` ([CommentedCodeCheck.java](https://github.com/SonarSource/sonar-python/blob/master/python-checks/src/main/java/org/sonar/python/checks/CommentedCodeCheck.java)). That pattern is the right first filter for Python too.

The rest of ruff does not fit. **FBT001 fires on every positional bool parameter whether or not the function branches on it**, and it exempts only operator dunders, setters and `@override` ([ruff FBT001](https://docs.astral.sh/ruff/rules/boolean-type-hint-positional-argument/)). The Go flagparam rule targets a narrower smell: one function doing two jobs. ruff's size rules report only breaches, with the value embedded in `message` as `(N > max)`. Their counting also departs from Go. C901 ignores `and`/`or`, which gocyclo counts. PLR0915 skips `for` and `return` and adds counts for elif, else, try and finally. **PLR1702 measures block depth of all kinds and is still preview-only** ([function_is_too_complex.rs](https://github.com/astral-sh/ruff/blob/main/crates/ruff_linter/src/rules/mccabe/rules/function_is_too_complex.rs); [pylint/helpers.rs](https://github.com/astral-sh/ruff/blob/main/crates/ruff_linter/src/rules/pylint/helpers.rs); [too_many_nested_blocks.rs](https://github.com/astral-sh/ruff/blob/main/crates/ruff_linter/src/rules/pylint/rules/too_many_nested_blocks.rs)). Under those rules, a "40 statements" limit would mean something different in Python than in Go. That breaks the one-scale requirement, so ruff's size rules are left out.

Three tools outside ruff fill the reuse gaps. **complexipy is the most faithful cognitive-complexity implementation**. It is Rust, MIT, version 9.0.0 (2026-11-13), and documents the paper's rules: hybrid elif/else, one increment per run of like boolean operators, +1 for recursion cycles, and one increment per `match`. Its default threshold is 15 with `>` failing, which matches gocognit `-over 15`. Its JSON gives every function's path, name, start and end lines and value ([complexipy README](https://github.com/rohaquinlop/complexipy); [understanding-scores.md](https://github.com/rohaquinlop/complexipy/blob/main/docs/understanding-scores.md); [utils.rs](https://github.com/rohaquinlop/complexipy/blob/main/crates/complexipy-core/src/utils.rs)). It scored all of Django in about 0.2 s ([benchmarks/competitors.md](https://github.com/rohaquinlop/complexipy/blob/main/benchmarks/competitors.md)). For duplication, **jscpd is already the front end's and the shell's dupl engine**. It tokenizes Python with Python's own comment and string rules, and it now also ships on PyPI, so it can sit in a uv project's `.venv` ([jscpd README](https://github.com/kucherenko/jscpd); [PyPI jscpd](https://pypi.org/pypi/jscpd/json)). pylint's R0801 is line-based (default 4 lines), so it cannot express "80 tokens" ([pylint symilar.py](https://raw.githubusercontent.com/pylint-dev/pylint/main/pylint/checkers/symilar.py)). For dead code, **vulture is MIT, maintained and the established choice**. Its confidence tiers are 100% for unreachable code and unused arguments and 60% for unused functions and classes. The 60% tier is where `getattr`, framework decorators and forward references cause false positives. Output is text in a fixed `file:line: unused <kind> 'name' (NN% confidence)` form ([vulture README](https://github.com/jendrikseipp/vulture)). The alternatives fare worse: deadcode is AGPL-3.0 and Beta, and skylos's broad scope and self-authored benchmark make it a poor fit for a low-noise gate ([deadcode README](https://github.com/albertas/deadcode); [skylos BENCHMARK.md](https://raw.githubusercontent.com/duriantaco/skylos/main/BENCHMARK.md)).

The leftover rules have no usable upstream. No maintained tool was found for commentdensity, restatedoc, LCOM4, passthrough or setter. mschwager's `cohesion` computes a different metric, is GPL and lacks JSON. pylint's W0246 catches only `super()` delegation, not forwarding to a field ([cohesion README](https://github.com/mschwager/cohesion); [pylint class_checker.py](https://raw.githubusercontent.com/pylint-dev/pylint/main/pylint/checkers/classes/class_checker.py)). **No Python tool reproduces funlen's statement or line counts or nestif's if-chain score**, and none counts returned-tuple arity. For import deny rules, ruff TID251 is too coarse: lifting it per path lifts every ban for that file. import-linter brings its own contract file, and no JSON output was confirmed for it ([ruff banned_api.rs](https://raw.githubusercontent.com/astral-sh/ruff/main/crates/ruff_linter/src/rules/flake8_tidy_imports/rules/banned_api.rs); [import-linter contract types](https://import-linter.readthedocs.io/en/stable/contract_types/)). The tool already has a `deny: pkg / allow-in / reason` schema, so matching Python imports against it in Go is less code and keeps one config.

## The project's interpreter is the only exact Python parser

The own-code rules need a Python AST. There are three ways to get one, and only one is both exact and pure Go. **tree-sitter would make the binary cgo**, and Go disables cgo when cross-compiling unless a C cross-compiler is supplied ([cmd/cgo](https://pkg.go.dev/cmd/cgo)). It would add a 3.4 MB generated C grammar ([binding.go](https://github.com/tree-sitter/tree-sitter-python/blob/v0.25.0/bindings/go/binding.go)). The grammar also has open gaps: PEP 696 type-parameter defaults are unsupported (issue #346) and PEP 758 bracketless `except` is reported to fail (issue #348) ([issue #346](https://github.com/tree-sitter/tree-sitter-python/issues/346); [issue #348](https://github.com/tree-sitter/tree-sitter-python/issues/348)). Worse, tree-sitter is error-tolerant and yields ERROR nodes instead of failing, so metrics on unsupported syntax would be silently wrong ([tree-sitter docs](https://tree-sitter.github.io/tree-sitter/using-parsers/)). **The pure-Go parsers are not usable.** gpython targets Python 3.4, and gopy's own README says its interpreter "does not run Python code yet" ([gpython README](https://github.com/go-python/gpython); [gopy README](https://github.com/tamnd/gopy)).

**CPython's `ast` and `tokenize`, run by the project's own interpreter, match that interpreter's grammar by definition.** They give line and end-line spans for every node and COMMENT tokens with positions, which is all the own-code rules need ([ast docs](https://docs.python.org/3/library/ast.html)). Running the helper with `-I` keeps the script's directory and the working directory off `sys.path` and ignores `PYTHON*` variables ([Python command line](https://docs.python.org/3/using/cmdline.html)), so a planted `ast.py` in the target repo cannot hijack it. This mirrors the existing pattern: the Go binary embeds `.mjs` runners and runs them with `node` ([web/node.go](../web/node.go)). The Python helper is a `go:embed`ded `.py` file, run once per project, not once per file, so interpreter startup is paid once per run. A SyntaxError is the right signal and becomes a `parse` finding, as in the shell checker. One limitation is real: if the venv interpreter is newer than `requires-python`, `ast` accepts the newer syntax, and `feature_version` is documented as best-effort only ([ast docs](https://docs.python.org/3/library/ast.html)). The helper therefore does not gate syntax by version. That job belongs to the project's own ruff `target-version`.

The helper only measures, and Go decides. It emits raw facts per file and function, and Go applies limits, report-only flags, excludes and prices from `.codequality.yml`. Thresholds therefore live in one place, the same `config.Rule` struct the Go, web and shell sides use ([config/shell.go](../config/shell.go)).

## Discovery stops at `.venv`, because `uv run` falls through to PATH

uv's documentation says a `uv run` command "can be provided by the project environment or exist outside of it". It also says `uv run` first ensures the project environment is up to date ([uv: Running commands](https://docs.astral.sh/uv/concepts/projects/run/)). Both are wrong for a gate. **`uv run ruff` silently runs whatever ruff is on PATH when ruff is not a project dependency**, and it creates or syncs `.venv` as a side effect. `uvx` runs tools "isolated from the project", so it ignores the version pinned in `uv.lock` ([uv: Tools](https://docs.astral.sh/uv/concepts/tools/)). The project venv is `.venv` at the workspace root unless `UV_PROJECT_ENVIRONMENT` points elsewhere, and a relative value resolves against the root ([uv: Project config](https://docs.astral.sh/uv/concepts/projects/config/)). The tool should therefore look only at `<env>/bin/<tool>`. That gives the lockfile's version with no side effects, and the error can say exactly what is missing. The single exception is jscpd. It falls back to the chain the shell checker already uses (front-end `node_modules`, the tool's own `CODEQUALITY_TOOLS`, PATH), because its version does not need to match a Python lockfile ([shell/dupl.go](../shell/dupl.go)).

Running ruff with `--isolated` ignores every configuration file, and an explicit `--select` overrides each resolved config ([Ruff configuration](https://docs.astral.sh/ruff/configuration/)). The tool's verdict therefore cannot change when a project edits `[tool.ruff]`. `--isolated` also skips the config discovery that would otherwise infer `target-version` from `requires-python`. The tool must read `requires-python` itself and pass `--target-version`.

## Go prices already sit between Sonar's and Qlty's

There is no reason to re-price for Python. The Go defaults use Sonar's and Qlty's "offset plus per unit over the limit" shape ([qlty-types lib.rs](https://github.com/qltysh/qlty/blob/main/qlty-types/src/lib.rs); [S3776.json](https://github.com/SonarSource/sonar-python/blob/master/python-checks/src/main/resources/org/sonar/l10n/py/rules/python/S3776.json)), and the Python prices should be the same Go defaults ([config/config.go](../config/config.go)). Take a function at cognitive complexity 25. **code-quality charges 10 + 10 × 2 = 30 min, Sonar 5 + 10 × 1 = 15 min, and Qlty 10 + 7 × 5 = 45 min** at its shipped threshold of 18 ([CognitiveComplexityFunctionCheck.java](https://github.com/SonarSource/sonar-python/blob/master/python-checks/src/main/java/org/sonar/python/checks/CognitiveComplexityFunctionCheck.java); [function_complexity.rs](https://github.com/qltysh/qlty/blob/main/qlty-smells/src/structure/checks/function_complexity.rs)). Sonar charges a flat 20 min for too many parameters or lines, so a 40-parameter function costs the same as a 14-parameter one ([S107.json](https://github.com/SonarSource/sonar-python/blob/master/python-checks/src/main/resources/org/sonar/l10n/py/rules/python/S107.json)). That is a flaw the per-unit model avoids. The grade bands (50/125/250/500 min per 1,000 lines) work out to Sonar's A-E debt-ratio bands at about 1 min per line instead of Sonar's 30 ([Sonar metrics definition](https://docs.sonarsource.com/sonarqube-server/latest/user-guide/code-metrics/metrics-definition/)). They are strict, but they are the same for every language, which is the point. One caution carries over: a 2020 study of 21 Java projects found SonarQube's remediation minutes mostly overestimated against real fix times ([Baldassarre et al. post-print](https://ricerca.uniba.it/retrieve/d4399710-e460-429b-aa4d-83400d01211d/PostPrint1-s2.0-S0950584919302113-main.pdf)). Minutes are a ranking scale, not a schedule.

**The ratchet's rule, file and function key fits function metrics better than the vendors' schemes.** Sonar matches issues by rule plus a whitespace-stripped hash of the first line, then by line and message. Qlty's CLI keeps any issue whose range touches an added line, even when the change lowered complexity ([Sonar issues overview](https://docs.sonarsource.com/sonarqube-community-build/user-guide/issues/solution-overview); [qlty diff.rs](https://github.com/qltysh/qlty/blob/main/qlty-analysis/src/git/diff.rs)). Comparing value and count per group against the base is fairer for metrics, and it survives body edits. A rename shows up as a new group, the same as in Go. Sonar also makes sure that tool or rule upgrades never create "new" issues on untouched code ([Sonar issues overview](https://docs.sonarsource.com/sonarqube-community-build/user-guide/issues/solution-overview)). The web ratchet already does the equivalent: it writes the base version of each changed file to a temporary tree and checks it with the same binaries ([web/ratchet.go](../web/ratchet.go)). The Python side should do the same with head's `.venv`, so a complexipy bump in `uv.lock` cannot make an untouched function look worse.

## Recommended design for `code-quality python`

### Rule table

Every finding carries `Rule`, `File`, `Func`, `Line`, `EndLine`, `Value` and `Limit`, exactly as on the Go side. "Fails" means the finding counts toward the ratchet verdict and is priced. Report-only findings cost 0 until they are promoted ([score/score.go](../score/score.go)).

| Rule | Source | Default limit and Python semantics | Fails? | Minutes + per unit |
|---|---|---|---|---|
| gocognit | complexipy JSON | value > 15, per function (nested defs count toward the outer one) | fails | 10 + 2 |
| gocyclo | own helper | value > 15. 1 + each if, elif, ternary, for, while, match case, except handler and comprehension `for`/`if` clause, + (operands − 1) per `and`/`or` chain | report-only | 5 + 1 |
| funlen | own helper | statements > 40 checked first, then lines > 60. Lines = `end_lineno − def lineno` (decorators excluded) minus comment-only lines and the docstring. Blank lines count (Go parity). Statements = funlen's 1 + nested bodies, with elif/else counted because they stand in for Go's `switch` | fails | 10 + 0.5 |
| nestif | own helper | value ≥ 4, per outermost `if` (nestif algorithm: nested `if` adds its if-depth, `elif` +1, `else` +1 and nests; loops, with and try do not nest). Tests included | fails | 10 + 3 |
| dupl | jscpd `--format python` | 80 tokens, tests excluded | fails | 15 + 0.5 |
| signature | own helper | params > 3 (self/cls excluded like a Go receiver; `*args` and `**kwargs` count 1 each; keyword-only params count) or results > 2 (fixed `tuple[...]` return annotation arity, else the widest `return a, b, ...`). `@overload` and `@override` exempt | fails | 10 + 5 |
| flagparam | own helper | bool parameter (annotated `bool`, `bool \| None`, `Optional[bool]`, or defaulting to `True`/`False`), positional or keyword-only, used in an `if`, `while` or ternary test, including under `not`/`and`/`or`. Dunders and `@override` exempt | fails | 15 |
| earlyreturn | ruff RET505, RET506, RET507, RET508 | else after return, raise, continue or break | fails | 2 |
| commentedcode | ruff ERA001 | consecutive ERA001 lines merged into one comment group, value = lines; lines matching `commentedcode.allow` dropped. Tests included | fails | 2 + 0.2 |
| commentdensity | own helper | comment-only lines in a function body > 6 (docstring excluded) | report-only | 10 + 1 |
| restatedoc | own helper | function or class docstring whose one sentence only restates the name (port of Go's `restates` word sets) | report-only | 1 |
| cohesion | own helper | classes with ≥ 4 stateful methods, LCOM4 > 1 (shared `self.attr` or `self.m()` call links methods; stateless and one-statement methods ignored, as in Go) | report-only | 60 + 30 |
| passthrough | own helper | ≥ 3 methods, and ≥ 75% of all methods, only `return self.<field>.<same name>(<same args>)` (Go constants) | fails | 30 + 5 |
| setter | own helper | `set_<x>` method storing a parameter in `self.<attr>` when the parameter is annotated `Callable[...]` or with a type matching `dependency-types`. Unannotated parameters are skipped | fails | 20 |
| testassert | ruff PT009, PT027 | unittest `self.assert*`, `assertRaises`. Test files only | fails | 1 |
| imports | own helper + Go matching | absolute module of each import (relative imports resolved) matched against `deny: pkg / allow-in / reason`. A `pkg` prefix also covers its submodules | fails | 15 |
| deadcode | vulture CLI (opt-in, `--deadcode`) | `--min-confidence 60`, kinds: function, method, class, unreachable code. Value = lines. Honours `[tool.vulture]` whitelists | report-only when enabled | 5 + 0.2 |
| parse | own helper | file the project interpreter's `ast.parse` rejects. The file is dropped from all other tools | fails | 30 |

Three choices are deliberate departures. **flagparam covers keyword-only bools** because the Go rule targets two behaviours in one function, not call-site readability. **funlen counts elif and else bodies** because Python has no `switch`, whose cases Go's counter does include ([rules/stmts.go](../rules/stmts.go)). **deadcode is report-only when enabled** because vulture's 60% tier is the documented noise source; this follows the front end's knip precedent. Nothing type-checks. mypy and pyrefly both emit JSON ([mypy command_line.rst](https://raw.githubusercontent.com/python/mypy/master/docs/source/command_line.rst); [pyrefly check.rs](https://raw.githubusercontent.com/facebook/pyrefly/main/pyrefly/lib/commands/check.rs)), but no Go rule corresponds and projects already run their own checker, so adding one would be a speculative rule. The optional `--llm` lane can take Python functions later on the same advice-only terms.

### Config block

```yaml
# Python (code-quality python). Concepts shared with Go keep the Go rule
# names, limits and prices. ruff, complexipy (and vulture for --deadcode)
# load from each project's .venv; jscpd from .venv, then the shell chain.
# A missing tool is an error, never a silent skip.
python:
  projects: [.]           # uv project roots: pyproject.toml, uv.lock, .venv
  exclude: ['(^|/)\.venv/', '(^|/)build/', '(^|/)dist/']
  tests: ['(^|/)tests?/', '(^|/)test_[^/]*\.py$', '_test\.py$', '(^|/)conftest\.py$']
  rules:
    gocognit: {min-complexity: 15}
    gocyclo: {min-complexity: 15, report-only: true}
    funlen: {lines: 60, statements: 40}       # comment and docstring lines do not count
    nestif: {min-complexity: 4, tests: true}
    dupl: {threshold: 80}                     # jscpd tokens; tests are left out
    signature: {max-params: 3, max-results: 2}
    flagparam: {enabled: true}
    earlyreturn: {enabled: true}
    commentedcode:
      tests: true
      allow: '^#\s*(fmt|py\w+|type|noqa|ruff|mypy|pragma)\b'  # Sonar S125 default, plus directives
    commentdensity: {max-comments: 6, report-only: true}
    restatedoc: {report-only: true}
    cohesion: {min-methods: 4, report-only: true}
    passthrough: {enabled: true}
    setter:
      dependency-types: (Service|Client|Store|Repo|Repository|Manager|Provider|Factory|Handler|Logger|Runner|Driver|Backend|Executor|Engine|DB|Conn|Pool|Session)$
    testassert: {enabled: true}
    imports:
      deny:
        - pkg: typer
          allow-in: ['(^|/)cli/']
          reason: CLI code lives only in the cli package
    deadcode: {enabled: false, report-only: true}
    parse: {enabled: true}
```

### Tool discovery order and errors

| Step | Looks at | On failure (error text, run stops) |
|---|---|---|
| 1. Project | each `python.projects` entry; requires `pyproject.toml` with `project.requires-python` | `python project src/x: no pyproject.toml` / `...: project.requires-python not set` |
| 2. Environment | `$UV_PROJECT_ENVIRONMENT` (relative to the root) else `<root>/.venv` | `src/x: no .venv; run "uv sync" in src/x` |
| 3. Interpreter | `<env>/bin/python`, runs the embedded helper with `-I` | `src/x/.venv/bin/python missing or not runnable: run "uv sync"` |
| 4. ruff, complexipy | `<env>/bin/ruff`, `<env>/bin/complexipy` | `ruff not in src/x/.venv (code-quality uses the version pinned in uv.lock): uv add --dev ruff && uv sync` |
| 5. vulture (with `--deadcode`) | `<env>/bin/vulture` | same form: `uv add --dev vulture` |
| 6. jscpd | `<env>/bin/jscpd`, then the existing shell chain | existing shell message, plus the `uv add --dev jscpd` option |

The tool never uses `uv run`, `uvx`, a PATH `python3` or a PATH ruff, and it checks no versions. Whatever `uv.lock` pins is the version.

### Invocations and parsing

ruff runs once per project: `ruff check --isolated --select ERA001,RET505,RET506,RET507,RET508,PT009,PT027 --target-version pyXY --output-format json --exit-zero -- <files>`. `pyXY` is the lower bound of `requires-python`, and a non-zero exit is an error that includes stderr. The parser reads only `code`, `filename`, `location.row`, `end_location.row`, `message` and `url` from the documented array of objects ([ruff render/json.rs](https://github.com/astral-sh/ruff/blob/main/crates/ruff_db/src/diagnostic/render/json.rs)). A null or unselected `code` is an error, never a skip. None of the selected rules carries a measured value, so no message parsing is needed: Value = 1, and commentedcode Value = lines in the group. If a later rule wraps a ruff size rule, its value comes from the message with `\((\d+) > (\d+)\)`, the format every C901/PLR09xx message uses.

complexipy runs as `complexipy <files> --output-format json --output - --ignore-complexity` and gives one entry per function with `path`, `function_name`, `complexity`, `line_start` and `line_end` ([cli-reference.md](https://github.com/rohaquinlop/complexipy/blob/main/docs/cli-reference.md)).

jscpd reuses the front end's JSON reader. vulture output is matched against the documented line format with a strict regex. Exit 3 means findings, and an unmatched line is an error.

The helper reads `{files, tests, cohesion/setter params}` as JSON on stdin and writes one JSON document. Per file it gives line counts and imports. Per function it gives qualname, `def` line, end line, decorator lines and the raw measures. It also gives classes and parse errors. The helper's function index is also the join table. **Every external finding gets its `Func` from the innermost function whose span contains its line** (a ruff row, a complexipy `line_start`, a jscpd clone start), and module-level findings get `Func = ""`. One qualname scheme (`Class.method`, `outer.inner`) then keys all rules. complexipy's `Outer::Inner::method` names are discarded.

### Ratchet compatibility

Nothing in `ratchet/` changes. Python findings use `Finding.Key()` = rule | file | func, so groups are compared by worst value and count exactly as Go's are ([ratchet.go](../ratchet/ratchet.go); [model/finding.go](../model/finding.go)). In `--diff` mode the Python checker mirrors `web/ratchet.go`. It writes the merge-base version of each changed `.py` file into a temp tree and runs the helper, ruff and complexipy there with head's `.venv`. It keeps only head findings that touch added lines and are new or worse. dupl and deadcode have no base, so their findings on added lines count as new, as on the web side. Baselines (`--baseline`) work unchanged. Density uses the per-directory line counts the helper returns, with the same counting the Go side uses.

### Test strategy

The tests are layered so that each layer catches what the others cannot.

**Parser unit tests** in Go use golden JSON captured from real runs of ruff 0.17.x, complexipy 9.x, jscpd (PyPI v5 and npm v4, since the v5 JSON field names were not verified) and vulture. They cover a null `code`, absolute and relative filenames, notebook `cell`, unparsable vulture lines, and a decorated function, to settle whether complexipy's `line_start` is the decorator or the `def` line.

**Helper tests** run the embedded script under every interpreter `uv python find 3.11 … 3.14` returns, against fixture files with expected measures. They include a parity corpus that ports the Go rules' own fixtures, such as nestif's README examples scoring 1 and 3 ([nestif README](https://github.com/nakabonne/nestif/blob/master/README.md)), funlen boundary cases at 40/41 statements and 60/61 lines, and LCOM4 and passthrough cases from `rules/clean_test.go`. Version-specific syntax (`type X = int`, PEP 695 generics, `match`) must parse on the interpreters that support it and produce a `parse` finding on those that do not.

**Discovery tests** build temp projects with no `pyproject.toml`, no `.venv`, `.venv` without ruff, and `UV_PROJECT_ENVIRONMENT` set. They assert the exact error text. They also put a fake `ruff` first on PATH and assert it is never executed.

**Ratchet tests** copy `shell/ratchet_test.go`: an unchanged function passes, a worsened one fails, a moved one passes, and a complexipy version change between base and head cannot fail the run.

**Acceptance** is a run on a real uv-managed repository that records the baseline, density and per-rule hit counts. Each report-only rule and ERA001's `allow` pattern are reviewed against those hits before anything is promoted, and the same run is repeated on Linux for the Linux build.

## Conclusion

Python can join the debt scale without new infrastructure. It needs no cgo, no second parser and no ratchet change, and it touches a third-party tool only where that tool is both maintained and semantically right. The real work is a few hundred lines of stdlib Python that port Go's own rule definitions, plus the function-span index that gives every external finding a stable ratchet key. The open risks are narrow and testable rather than structural. They are complexipy's treatment of nested defs against gocognit's closure nesting, ERA001 noise on real code, jscpd v5's JSON shape, and how much of vulture's 60% tier survives review. Suppression is one further question to settle before release. ruff and complexipy honour their own `noqa` comments, so the team should decide whether the gate respects them or disables them in favour of a single `# codequality: allow <rule> <reason>` convention.
