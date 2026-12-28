# code-quality

`code-quality` measures code-quality debt in any repository and keeps it from
growing. It ranks findings by package and function (complexity, length,
nesting, duplication, cohesion, signatures, commented-out code, dead code and
more), prices them in minutes of debt with an A to E grade, and can
**ratchet**: fail only on findings that are new or worse than a git base or a
saved baseline, so old debt never blocks a change.

| Subcommand | Checks |
|---|---|
| `check` | every checker below that applies to the repository |
| `go` | Go: complexity, length, nesting, duplication, cohesion, signatures, named results, flag parameters, commented-out code, test style, import rules, setters, comments, dead code (`--deadcode`) |
| `bash` (`sh`, `shell`) | shell scripts: complexity, length, nesting, logic outside functions, duplication, else after exit, positional parameters, flag parameters, ShellCheck, shfmt formatting, commented-out code, comments |
| `python` (`py`) | Python (uv projects): complexity, length, nesting, duplication, signatures, flag parameters, else after return, commented-out code, test assertions, cohesion, pass-through classes, setters, import rules, dead code (`--deadcode`) |
| `java` | Java: complexity, length, nesting, duplication, signatures, flag parameters, else after return, commented-out code, test assertions, cohesion, pass-through classes, setter and field injection, static initialization, comments, import rules, unused private methods (`--deadcode`) |
| `rust` | Rust: complexity, length, nesting, duplication, signatures, flag parameters, else after an early exit, file size, import rules, and syntax errors |
| `web` | Vue and TypeScript: complexity, size, template rules, naming, duplication, dead code (ESLint, jscpd, knip) |
| `i18n` | message IDs in a flat `id: text` YAML catalogue |

The checks are deterministic and their numbers match golangci-lint v1.64
where a rule mirrors one. An optional LLM plugin can add advice; it never
fails a run. Every rule is described in [docs/rules.md](docs/rules.md).

**AI agents:** start with [AGENTS.md](AGENTS.md), a step-by-step guide to
configuring the tool for a repository.

## Install

From source (needs Go 1.26.3 or newer):

```bash
git clone <repository URL> code-quality && code-quality/scripts/install.sh
```

The installer builds the binary into `~/.local/bin/code-quality`
(`PREFIX=/usr/local` installs to `/usr/local/bin`, `BIN=dir` to any
directory; it uses sudo only for a directory you chose that you cannot
write). When npm is present it also installs the jscpd fallback into
`~/.local/share/code-quality/tools` (`make tools`), where every
code-quality binary looks for it. It then warns if the directory is not on PATH and
prints the prerequisite report. Running it again updates the install.

Each checker needs some optional tools; a missing one is an error for that
checker, never a silent skip:

| Subcommand | Needs |
|---|---|
| `go`, `i18n` | nothing |
| `bash` | [ShellCheck](https://www.shellcheck.net) on PATH; jscpd for duplication (the front-end project's `node_modules`, else code-quality's own from `make tools`, else PATH) |
| `web` | Node.js, and in each front-end project's `node_modules`: ESLint, typescript-eslint, eslint-plugin-vue, jscpd, knip |
| `python` | ruff, complexipy and jscpd in the project's uv environment (`uv add --dev ruff complexipy jscpd`), plus vulture for `--deadcode` |
| `java` | a JDK 17 or newer (`JAVA_HOME`, else PATH) and PMD 7 (`make java-tools`, or `pmd` on PATH); no build or classpath |
| `rust` | `make rust-tools` builds the source parser with Cargo and installs it in the tools directory. Duplication uses jscpd 5 from `make tools` or PATH. |

`make doctor` (or `scripts/doctor.sh`) prints which of these are found and
the brew and apt commands for the missing ones, without installing anything.
`make tools` installs code-quality's jscpd into
`~/.local/share/code-quality/tools` (`$XDG_DATA_HOME` is honoured;
`CODEQUALITY_TOOLS=dir` overrides it for both `make tools` and the binary).

Without installing, run `bin/code-quality` from the clone: it rebuilds into
`~/.cache/code-quality` when the sources change, then runs the checker.

Machines without Go: `make release` builds static binaries for macOS and
Linux (arm64, amd64) into `dist/`, with `SHA256SUMS`. Copy the one for the
platform to the machine, `chmod +x` it and put it on PATH as
`code-quality`; it needs nothing else.

## Quick start

```bash
code-quality --repo ~/src/my-project check               # full report of everything that applies
code-quality --repo ~/src/my-project --base main check   # ratchet: fail only on new or worse findings
```

More:

```bash
code-quality --repo . go internal/...                    # one checker, one subtree
code-quality --repo . --base origin/main rust src         # Rust ratchet on one subtree
code-quality --repo . --json report.json --md report.md go
code-quality --repo . --write-baseline .cq-baseline.json check   # accept today's debt...
code-quality --repo . --baseline .cq-baseline.json check         # ...and fail only on new debt
code-quality --repo . --fail check                       # full report that fails on any failing-rule finding
```

- `--repo` (alias `--root`): the repository. Without it, the git top level of
  the working directory. With it, relative PATH arguments are inside that
  repository.
- `--base REF` (alias `--diff`): judge only what changed since the merge base
  with REF. Uncommitted and untracked changes count.
- The last line of the output is always
  `CODEQUALITY REPORT|PASS|FAIL|ERROR ... revision=<commit>`. The exit status
  is 0 for a report or pass, 1 for a fail and 2 for an error.
- `revision=` is the last field: the full commit the binary was built from,
  with `+dirty` after it when that tree had uncommitted changes, or `unknown`
  when the build carries no commit (`go run`, sources without git).
- `check` prints each checker's report under `== code-quality <name>` and
  ends with one summary line, for example
  `CODEQUALITY FAIL check: go failed (of go, bash) revision=<commit>`.

## Configure it for your project

Settings are YAML. Unset keys keep the built-in defaults. They come from the
first of these that exists:

1. `--config FILE`
2. `--profile NAME`, a built-in profile (`default`)
3. `.codequality.yml` at the repository root
4. the `default` profile ([cmd/code-quality/profiles/default.yml](cmd/code-quality/profiles/default.yml))

To tune a repository, copy the default profile to `.codequality.yml` at its
root and edit it. [examples/go-vue-monorepo.codequality.yml](examples/go-vue-monorepo.codequality.yml)
shows a fuller setup with every block. Common changes:

```yaml
exclude:                       # path regexps, relative to the repository root
  - ^third_party/
rules:
  funlen:
    lines: 80                  # loosen a limit
  cohesion:
    enabled: false             # turn a rule off
  gocyclo:
    report-only: true          # show it, never fail on it
frontend:
  projects: [web]              # npm projects for `web`; each needs ESLint, jscpd and knip installed
  project-rules:               # the project's own ESLint rules, ratcheted like the built-in ones
    acme/style-tokens:
      module: eslint-rules/style-tokens.mjs   # relative to the project; exempt a line with
                                              # `// acme-style-tokens-exempt: <reason>`
      files: ['src/**/*.tsx']                 # optional; project rules also read .tsx and .jsx
i18n:
  catalog: locales/en.yml      # turns on `i18n`
```

Unknown keys are errors, so a typo never silently does nothing.

## Detect strings that should be named

The [`magicstrings` rule](docs/rules.md#strings-that-could-be-constants-or-enums)
flags repeated literals and candidates for named states or modes in Go,
Bash, JavaScript, TypeScript, Vue, Python and Java. It is report-only by default.
Set `magicstrings.report-only: false` under the relevant language's rules
to enforce it with the ratchet.

## Use it in CI

Any CI system works the same way: check out the change with enough history
for the merge base, make the binary available (install it, or copy a
`make release` binary), and ratchet against the target branch. The exit
status decides the job:

```bash
code-quality --repo . --base origin/main check
```

## Call it from other tools

Run it with `--repo` and read the last line, or write `--json` and read
`findings` (each has `rule`, `file`, `line`, `func`, `value`, `limit`,
`message`):

```bash
out=$(code-quality --repo "$dir" --base "$base" check 2>&1); rc=$?
verdict=$(printf '%s\n' "$out" | tail -n 1)    # CODEQUALITY PASS|REPORT|FAIL|ERROR ... revision=<commit>
```

## LLM plugin (optional, experimental)

`--llm` asks a language model about reuse, naming, comments and how to split
long functions (Go, web, Python, Java and bash). It is off unless you pass `--llm`, its findings
are advice only (they never fail a run or add debt), answers are cached by
content, and `llm.max-calls` bounds the calls per run. If no provider is
available, the run notes it and carries on.

There are two ways to reach a model:

- **Completions:** code-quality calls a model API directly (any
  OpenAI-compatible endpoint, hosted or local).
- **Agent harnesses:** code-quality hands each question to a coding-agent
  CLI you already use (Claude Code, Codex, Gemini CLI, Aider and others), so
  that tool's login, model and provider do the work. Every preset runs the
  agent non-interactively and read-only: no file edits, no shell.

Choose with `llm.provider` in the settings or `--llm-provider` (env
`CODEQUALITY_LLM_PROVIDER`):

| Provider | What it does |
|---|---|
| `auto` (default) | opencode if it is installed (and lists `llm.opencode-model` when set), else the OpenAI-compatible endpoint if one is set, else skip with a note |
| `openai` (alias `api`) | completions from any OpenAI-compatible server (OpenAI, vLLM, llama.cpp, Ollama, LM Studio...): `llm.url` (base URL ending in `/v1`) and `llm.model`, or `--llm-url` and `--llm-model` |
| `agent` | an agent CLI from the table below: `llm.agent` (or `--llm-agent`), its model `llm.agent-model` (or `--llm-agent-model`), extra flags `llm.agent-args` |
| `opencode` | opencode's read-only `plan` agent, checking first that opencode lists `llm.opencode-model` |
| `command` | your own program, `llm.command: [argv...]`: it gets `{"system": "...", "user": "..."}` as JSON on stdin and prints a `{"findings": [...]}` object on stdout (other text around it is ignored); a non-zero exit stops the LLM part for that run |

Agent CLIs with a read-only preset (`llm/agents.yml`; flags and sources in
[docs/research-agent-clis.md](docs/research-agent-clis.md)):

| `llm.agent` | CLI | Read-only through |
|---|---|---|
| `claude` | Claude Code | `-p` with tools limited to Read, Grep, Glob; no MCP; `dontAsk` permissions |
| `codex` | OpenAI Codex CLI | `exec --sandbox read-only --disable shell_tool` |
| `gemini` | Gemini CLI | default approval mode (headless denies prompts); add a `~/.gemini/policies` file denying writes and shell to be sure |
| `opencode` | opencode | the `plan` agent |
| `kilo` | Kilo Code CLI | the `ask` agent |
| `pi` | pi coding agent | tools limited to read, grep, find, ls; no MCP, no extensions |
| `goose` | Goose | no profile, so no tool extensions; pass the provider with `agent-args: [--provider, NAME]` |
| `aider` | Aider | ask mode, dry run, no git, no history files |
| `grok` | xAI Grok Build | tool allowlist and `dontAsk`; this combination is not yet verified upstream |

Cline, OpenHands and Warp have no preset: none documents a non-interactive
read-only mode (their headless runs approve edits and commands), so
code-quality will not drive them on its own. If you accept that risk, run
them through the `command` provider with your own wrapper.

```yaml
# completions
llm:
  provider: openai
  url: http://localhost:8000/v1
  model: my-model
  api-key-file: ~/.config/code-quality/key   # optional

# or an agent harness
llm:
  provider: agent
  agent: claude
  agent-model: sonnet
```

```bash
code-quality --repo . --llm --llm-provider agent --llm-agent codex --base main go
code-quality --repo . --llm --llm-provider openai --llm-url http://localhost:11434/v1 --llm-model my-model go
```

API keys never go in the settings. The `openai` provider sends a bearer key
read from the file `llm.api-key-file` (a leading `~/` is your home
directory), else from the environment variable named by `llm.api-key-env`
(default `CODEQUALITY_LLM_API_KEY`); a local server needs none. Agent CLIs
use their own login.

Adding an agent CLI is a new entry in `llm/agents.yml` (its binary, its
headless read-only arguments with `{prompt}` and `{options}`, its model
flag). In Go code, `llm.Register(name, factory)` adds a provider, and
`llm.Completer` is the interface a provider implements
(`Complete(ctx, system, user)` and `Model()`).

## Develop

```bash
make test           # go test ./...
make vet
make self-check     # all languages, with uv, a JDK, make tools, make java-tools and make rust-tools
```

The web tests that run ESLint skip unless `CODEQUALITY_WEB_NODE_MODULES`
names a `node_modules` with eslint, typescript-eslint, eslint-plugin-vue,
jscpd and knip.

Layout: `cmd/code-quality` is the CLI (flags, profiles, output); the checks
live in `rules` and `service` (Go), `shell`, `python`, `java` (with an embedded
helper in `java/helper`), `rust` (with a separately installed parser in `rust/helper`),
`web` (with embedded Node runners in `web/node`) and
`i18n`. No language builds on another: what they share lives in `base` (rules
that need only names, lines and text), `measured` (findings from a helper's
measures), `config`, `ratchet`, `gitdiff`, `score` and `report`; `llm` is the
optional plugin.

## License

MIT; see [LICENSE](LICENSE).
