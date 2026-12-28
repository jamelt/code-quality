# Start here: setting up code-quality for a project (for AI agents)

You are an AI agent asked to set up, configure or run `code-quality` on a
repository. Follow these steps in order. Humans should read the
[README](README.md); every rule is in [docs/rules.md](docs/rules.md).

## What the tool is

- One CLI, `code-quality`. It finds code-quality debt (complexity, length,
  nesting, duplication, cohesion, signatures, commented-out code, dead code)
  in Go, shell scripts, Python, Java, Rust, Vue/TypeScript and message catalogues, prices it in
  minutes, and grades it A to E.
- Its main use is the **ratchet**: `--base <ref>` (or `--baseline <file>`)
  fails only on findings that are new or worse, so existing debt never
  blocks a change.
- Output: a text report, and always a last line
  `CODEQUALITY REPORT|PASS|FAIL|ERROR ... revision=<commit>` (the commit the
  binary was built from; `+dirty` if that tree had changes, or `unknown`).
  Exit status 0 = report or pass, 1 = fail, 2 = error. `--json FILE` writes
  every finding (`rule`, `file`, `line`, `func`, `value`, `limit`, `message`).

## Step 1: make sure the tool runs

```bash
command -v code-quality || <code-quality checkout>/scripts/install.sh   # installs ~/.local/bin/code-quality
code-quality --help
<code-quality checkout>/scripts/doctor.sh                               # which optional tools are missing
```

No checkout? `git clone <repository URL> code-quality && code-quality/scripts/install.sh`
(needs Go 1.26.3+), or copy a static binary built with `make release` in a
checkout (`dist/code-quality-<os>-<arch>`). If the installer warns that
`~/.local/bin` is not on PATH, call the binary by its full path.

`go` and `i18n` need nothing else. `bash` needs `shellcheck` on PATH.
`java` needs a JDK 17+ (`JAVA_HOME`, else PATH) and PMD 7 (`make java-tools`
in the checkout, or `pmd` on PATH); it needs no build of the project.
`rust` needs the parser installed by `make rust-tools` in the checkout.
Duplication needs jscpd 5 from `make tools` or PATH.
Cargo builds the parser during installation. The checker reads the target
project’s source and manifest data directly.
`web` needs Node.js and, in each front-end project, `npm install` with
ESLint, typescript-eslint, eslint-plugin-vue, jscpd and knip. `python` needs `uv add --dev ruff complexipy jscpd` in the project
(and vulture for `--deadcode`). Shell duplication needs jscpd (a front-end
project's `node_modules`, code-quality's own from `make tools`
(`~/.local/share/code-quality/tools`), or PATH). The doctor prints the
install command for each missing tool. A missing tool is an error (exit 2),
never a silent skip: install it or disable that rule.

## Step 2: look at the target repository

Answer these before writing any settings:

1. Which languages does it have? Go files, shell scripts (`.sh`, `.bash`,
   `.bats`, or a bash/sh shebang), npm projects with `.vue`/`.ts`
   (directories with a `package.json`), Python uv projects (directories
   with a `pyproject.toml`; is the venv synced?), Java files, Rust files, a flat
   `id: text` YAML message catalogue?
2. Which paths are not the team's own code: vendored or copied third-party
   code, generated code without a `Code generated ... DO NOT EDIT` header,
   fixtures?
3. What is the main branch the ratchet should compare against (`main`,
   `master`, `develop`)?
4. Does the repository already have `.codequality.yml`? If so, edit it;
   don't start over.

Then see what the defaults find:

```bash
code-quality --repo <repo> check
```

`check` runs `go` when there are Go files, `bash` when there are scripts and
`python` when the root (or a `python.projects` entry) has a `pyproject.toml`,
`java` when there are `.java` files and `rust` when there are `.rs` files.
`web` and `i18n` run only once the settings name their projects or catalogue.

## Step 3: write `.codequality.yml` at the repository root

Start from [cmd/code-quality/profiles/default.yml](cmd/code-quality/profiles/default.yml).
[examples/go-vue-monorepo.codequality.yml](examples/go-vue-monorepo.codequality.yml)
shows every block. Keep the file small: only keys that differ from the
defaults. Unknown keys are errors, so a run proves the file is valid.

| Situation | Setting |
|---|---|
| copied third-party or generated code | `exclude: ['^path/']` (regexps on slash paths relative to the root) |
| a front end | `frontend.projects: [web]`, plus `frontend.exclude`, `frontend.tests`, `frontend.shared` |
| Python projects not at the root, or several | `python.projects: [backend, tools/cli]`; each needs `uv add --dev ruff complexipy jscpd` and `uv sync` |
| a Python package that must stay inside one layer | `python.rules.imports.deny: [{pkg: myapp.api, allow-in: ['^src/myapp/(api|cli)/'], reason: ...}]` |
| the project's own ESLint rule | `frontend.project-rules: {acme/style-tokens: {module: eslint-rules/style-tokens.mjs}}` (see docs/rules.md, Project rules) |
| a required template or style language | `frontend.rules.blocklang.template: pug`, `style: stylus` (default: any) |
| a message catalogue | `i18n.catalog: locales/en.yml` |
| Spring-style injection constructors | `java.rules.signature.constructors: '(Service\|Controller)$'` |
| an older Java language level than the JDK's | `java.release: 11` |
| a Rust edition override for a non-Cargo layout | `rust.edition: 2021` |
| custom Rust test paths | `rust.tests: ['(^\|/)tests/', '^integration/']` |
| shell helpers that end a guard like `die` | `shell.guards: [exit, return, die, ...]` |
| an architecture rule (package X only under path Y) | `rules.imports.deny: [{pkg: ..., allow-in: [...], reason: ...}]` |
| one rule's exception for some paths | `rules.<rule>.exclude: ['^path/']` |
| a rule that is too noisy for now | `rules.<rule>.report-only: true` (keep it visible; don't disable it) |

Rule keys: Go rules under `rules:` (`gocognit`, `gocyclo`, `funlen`,
`nestif`, `dupl`, `cohesion`, `passthrough`, `earlyreturn`, `signature`,
`namedresults`, `flagparam`, `commentedcode`, `testassert`, `imports`, `init`,
`setter`, `funcfields`, `restatedoc`, `commentdensity`, `stepdown`, `mnd`, `magicstrings`,
`swallowed`, `condition`, `negation`, `filesize`, `typesize`, `noisecomment`,
`deadcode`);
front-end rules under `frontend.rules:`; shell rules under `shell.rules:`;
Python rules under `python.rules:`; Java rules under `java.rules:`.
Rust rules are under `rust.rules:`.
Each rule takes `enabled`, `report-only`, `tests`, `report-only-tests`, `exclude`, `minutes`,
`per-unit` and its limit (`min-complexity`, `lines`, `statements`,
`threshold`, `max-params`, `max-results`, `max-comments`, `max-operators`, `max-methods`, ...).

Rules for you as the configuring agent:

- **Don't raise limits or disable rules just to get a pass.** Existing debt
  is what the ratchet is for. Change a limit only when the user asks or the
  team's own standard differs, and say so.
- **Exclude only code the team does not own.** Never exclude a directory
  because it has many findings.
- **Never put API keys or tokens in the settings.** Use `llm.api-key-env` or
  `llm.api-key-file`.

Check the file after each change:

```bash
code-quality --repo <repo> check                # must not end in CODEQUALITY ERROR
```

## Step 4: choose how the ratchet runs

- **Against a branch** (CI, pull requests):
  `code-quality --repo <repo> --base <main branch> check`. Needs the base
  branch's history (CI: `fetch-depth: 0`).
- **Against a saved baseline** (no shared base branch, or to accept today's
  debt once):

  ```bash
  code-quality --repo <repo> --write-baseline .codequality-baseline.json check
  code-quality --repo <repo> --baseline .codequality-baseline.json check
  ```

  Commit the baseline file if the team agrees; regenerate it only on
  purpose.

## Step 5: wire it into CI or a tool

The README shows the CI command. Any caller should:

1. Run `code-quality --repo <dir> --base <ref> check` (or one subcommand).
2. Use the exit status (0 pass or report, 1 fail, 2 error), or parse the last
   line.
3. Show the report text to whoever must fix the findings. With `--json`,
   read the `new` list for the findings that failed the ratchet.

## Step 6 (optional): the LLM plugin

Only if the user wants LLM advice. It is experimental, advice-only and never
fails a run.

```yaml
llm:
  provider: openai            # completions; or `agent` with agent: claude|codex|gemini|... (an agent CLI, read-only)
  url: http://localhost:8000/v1
  model: <model name>
  api-key-env: CODEQUALITY_LLM_API_KEY
```

Run with `--llm`. Use `provider: command` with `command: [prog, args...]` to
plug in any program: it gets `{"system": "...", "user": "..."}` on stdin and
prints `{"findings": [...]}`. See the README for details.

## Report back to the user

Say which checkers apply, what you put in `.codequality.yml` and why (each
exclusion and changed limit), the grade and finding count from a full
report, and the exact command CI or the tool should run.
