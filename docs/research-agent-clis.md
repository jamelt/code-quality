# Coding-agent CLIs: one-shot, read-only, non-interactive use

Researched 2026-11-24 from official docs and source. Goal: a program sends one prompt,
reads one answer from stdout, and the agent must not edit files or run shell commands.

Locally installed and `--help`-checked on this Mac: `opencode` v2.3.2, `claude` 2.1.325,
`pi` 1.6.0. Everything else comes from web docs or source only. Nothing here ran a prompt.

`UNVERIFIED` marks claims no official source confirmed.

## Summary table

| Tool (binary) | One-shot argv | Prompt input | Read-only control | Model flag | Output formats | Clean stdout? | Writes in cwd / session store | Exit codes |
|---|---|---|---|---|---|---|---|---|
| opencode (`opencode`) | `opencode run [msg]` | arg; stdin appended (or sole input) | custom agent with `edit`/`shell` deny rules; never pass `--auto` (non-interactive run auto-rejects "ask") | `-m provider/model` | `--format default\|json` | yes: tool lines and warnings go to stderr | sessions in opencode's DB (`opencode debug paths db`); `--archived` hides them | 1 on error |
| Codex (`codex`) | `codex exec [PROMPT]` | arg, or stdin (`-` or no arg); stdin appended as `<stdin>` | `--sandbox read-only` (the default) + `--disable shell_tool` | `-m` | text, `--json` (JSONL), `--output-schema` | yes: only the final message; progress on stderr | needs git repo unless `--skip-git-repo-check`; `--ephemeral` = no rollout files | UNVERIFIED |
| Claude Code (`claude`) | `claude -p [prompt]` | arg and/or stdin (10 MB cap) | `--tools "Read,Grep,Glob"` + `--disallowedTools "mcp__*"` + `--permission-mode dontAsk` | `--model` | `--output-format text\|json\|stream-json` | yes; but in-run failures print as the result on stdout | `--no-session-persistence` | 0 ok, non-zero fail, 143 on SIGTERM |
| pi (`pi`) | `pi -p [msgs]` | args; piped stdin prepended to the first prompt | `--tools read,grep,find,ls` (or `--no-tools`) + `--no-mcp --no-extensions` | `--model` (`--provider`) | `--mode text\|json\|rpc` | yes: errors and warnings on stderr | `--no-session` | non-zero on error, aborted or `length` stop |
| Kilo Code (`kilo`) | `kilo run [message..]` | arg (stdin UNVERIFIED) | `--agent ask`; never pass `--auto` | `-m provider/model` | `--format default\|json` | UNVERIFIED (opencode fork) | DB (`kilo db path`) | 0 ok, 1 error or any auto-rejected permission, 124 timeout |
| Goose (`goose`) | `goose run -t TEXT` | `-t`, or `-i FILE` (`-i -` = stdin) | `--no-profile` with no `--with-builtin`, so no extensions/tools load | `--provider`, `--model` | `--output-format text\|json\|stream-json` | with `-q` | `--no-session` | 1 on error (source) |
| Cline (`cline`) | `cline [prompt]` | arg; stdin piped as context | none documented; a prompt runs in **yolo** by default; `--auto-approve false` / `--plan` behaviour headless is UNVERIFIED | `-m` | text, `--json` (JSONL; final in `run_result`) | errors on stderr as JSON | `~/.cline/data` (`--data-dir`) | UNVERIFIED |
| OpenHands (`openhands`) | `openhands --headless -t TEXT` | `-t` or `-f FILE` | **none**: headless always auto-approves | none; `LLM_MODEL` env + `--override-with-envs` | text, `--json` (JSONL) | UNVERIFIED | `~/.openhands/` | UNVERIFIED |
| Gemini CLI (`gemini`) | `gemini -p TEXT` | `-p` (appended to stdin); non-TTY also triggers headless | `--approval-mode default` (confirm-needing tools are denied headless) + deny policy in `~/.gemini/policies/` | `-m` | `-o text\|json\|stream-json` | UNVERIFIED | UNVERIFIED | 0, 1, 42 input error, 53 turn limit |
| Aider (`aider`) | `aider --message TEXT` | `--message` / `--message-file` | `--chat-mode ask` (+ `--dry-run`, `--no-auto-commits`) | `--model` | text only | **no**: banner and repo info on stdout | `.aider*` history files in git root; flags below | UNVERIFIED |
| Grok Build (`grok`, xAI official) | `grok -p TEXT` | `-p`, `--prompt-file`, `--prompt-json`; stdin **not** read | `--tools "read_file,grep,list_dir"` / `--disallowed-tools`; `--deny` rules | `-m` | `--output-format plain\|json\|streaming-json\|streaming-messages-json` | yes: logs and updates on stderr | `~/.grok/sessions` (no off switch) | 0, 1, 130, 143 |
| grok-cli (community, `grok`) | `grok -p TEXT` | `-p`/`--prompt` | none documented | `GROK_MODEL` env | text, `--format json` | UNVERIFIED | `.grok/settings.json` | UNVERIFIED |
| Warp (`warp` / legacy `oz`) | `oz agent run --prompt TEXT` (legacy); `warp` has no documented one-shot mode | `--prompt` | profiles only; default CLI profile "broadly permissive"; no read-only flag | `--model` | none documented for `agent run` | UNVERIFIED | UNVERIFIED | UNVERIFIED |

## Per-tool notes

### opencode
- Install: `curl -fsSL https://opencode.ai/v2/install | bash`, `npm i -g @opencode/cli@latest`, or `brew install anomalyco/tap/opencode-v2`. Source: https://github.com/anomalyco/opencode (README).
- Flags (local `opencode run --help`, v2.3.2): `-m/--model provider/model#variant`, `--agent`, `--format default|json`, `-f/--file`, `--title`, `--archived` ("useful for scripted or CI runs"), `--auto` ("Auto-approve permissions that are not explicitly denied"), `--thinking`. Global: `--standalone` (private server instead of the background service), `--server URL`, `--log-level`, `--print-logs`. Docs: https://opencode.ai/docs/cli/ (says only `opencode run "..."`, prompt as an argument).
- Source behaviour (`packages/cli/src/run/run.ts`, `run/noninteractive.ts`, `run/ui.ts` on branch `dev`):
  - With an argument, piped stdin is appended to it. Without one, stdin is the whole prompt.
  - Without `--auto`, every permission request is **auto-rejected**: a `! permission requested: …; auto-rejecting` line goes to stderr, and the model is told to continue without the action.
  - `UI.println` writes to stderr. Final assistant text goes to stdout as plain lines when stdout is not a TTY. `--format json` writes JSONL events to stdout.
  - Errors set exit code 1.
- Read-only: in V2 config the key is a `permissions` array. The old `permission`/`tools` maps are legacy. https://opencode.ai/docs/permissions/ and https://opencode.ai/docs/agents/
  - Define an agent (for example `.opencode/agents/readonly.md` or `agents.readonly` in `opencode.jsonc`) with `{action:"edit",resource:"*",effect:"deny"}` and `{action:"shell",resource:"*",effect:"deny"}`. `edit` covers edit, write and patch. Run it with `--agent readonly`.
  - The built-in `plan` agent "explores and plans without editing normal project files" but may write plan files, and its shell default is not documented (UNVERIFIED).
- `OPENCODE_CONFIG`, `OPENCODE_CONFIG_CONTENT` and `OPENCODE_CONFIG_DIR` appear in the v2.3.2 binary's strings, but the docs pages I read do not mention them. How they behave is UNVERIFIED.
- No git repo needed (none documented).

### OpenAI Codex CLI
- Install: `npm install -g @openai/codex` or `brew install --cask codex`. https://github.com/openai/codex
- Non-interactive guide (https://developers.openai.com/codex/noninteractive, now redirects to https://learn.chatgpt.com/docs/non-interactive-mode):
  - Only the final agent message goes to stdout. Progress goes to stderr.
  - `codex exec -` reads the prompt from stdin.
  - The default sandbox is read-only.
  - It needs a Git repo unless you pass `--skip-git-repo-check`.
  - `--ephemeral` skips the session rollout files.
  - `--full-auto` is no longer supported.
  - Auth: saved login, or `CODEX_API_KEY` for one run.
  - `--ignore-user-config` and `--ignore-rules` skip user config and rules files.
- Flags (https://learn.chatgpt.com/docs/developer-commands?surface=cli; source `codex-rs/exec/src/cli.rs`, `codex-rs/utils/cli/src/shared_options.rs`):
  - `-m/--model`, `-s/--sandbox read-only|workspace-write|danger-full-access`
  - `--json`, `-o/--output-last-message FILE`, `--output-schema FILE`, `--color always|never|auto`
  - `-c key=value`, `-p/--profile`, `--oss`, `-C/--cd`
  - Avoid `--approve-for-me` and `--dangerously-bypass-approvals-and-sandbox`/`--yolo`.
- No shell at all: `--disable shell_tool`, which is equivalent to `-c features.shell_tool=false`. `--disable` is defined in `codex-rs/cli/src/main.rs`, and `shell_tool` is a stable feature, on by default, in `codex-rs/features/src/lib.rs`.
  - Without it, read-only mode still lets the model run commands inside a read-only sandbox.
  - With shell disabled, the agent can no longer read files through shell commands either. How much it can then read is UNVERIFIED.
- Approval policy values are `on-request` and `never` (`approval_mode_cli_arg.rs`). Whether `exec` accepts `-a` and what its default is: UNVERIFIED.
- Exit codes: not documented (UNVERIFIED).

### Claude Code
- Install: `curl -fsSL https://claude.ai/install.sh | bash`, `brew install --cask claude-code`, or `npm install -g @anthropic-ai/claude-code@latest`. https://code.claude.com/docs/en/setup
- Headless (https://code.claude.com/docs/en/headless):
  - `-p/--print`; reads stdin (10 MB cap).
  - `--output-format text|json|stream-json`. With `json`, the answer is in `.result`.
  - Exit 0 on success, non-zero on failure. A failure inside the run (for example missing auth) is printed **as the result on stdout**, so check the exit code. SIGTERM gives 143.
  - `--bare` skips hooks, CLAUDE.md, MCP, plugins and memory, and needs `ANTHROPIC_API_KEY` (no OAuth). It is recommended for scripts.
  - `-p` runs start in Manual mode. `dontAsk` denies anything that would prompt.
  - `--permission-prompts none` denies prompts that a host would otherwise answer.
- Flag rows (https://code.claude.com/docs/en/cli-reference):
  - `--tools ""` disables all built-in tools. `--tools "Read,Grep,Glob"` restricts to those. The macOS/Linux default set leaves out Glob and Grep, and `--tools` does not affect MCP tools.
  - `--disallowedTools "mcp__*"` removes MCP tools.
  - `--permission-mode default|acceptEdits|plan|auto|dontAsk|bypassPermissions`
  - `--model`, `--max-turns`, `--no-session-persistence`, `--strict-mcp-config`
  - `--restricted` removes command-running tools and ignores user and project settings.
- No git repo needed. Transcripts go to `~/.claude/projects/…` unless you pass `--no-session-persistence`.

### pi (Mario Zechner)
- Confirmed: `@mariozechner/pi-coding-agent` (repo badlogic/pi-mono) is **deprecated** on npm with the message "please use @earendil-works/pi-coding-agent instead going forward". The last version is 0.73.1 (2026-05-07). The current package is `@earendil-works/pi-coding-agent` 1.6.0, repo https://github.com/earendil-works/pi, author Mario Zechner. Source: npm registry, and package.json of the local install.
- Install: `npm install -g --ignore-scripts @earendil-works/pi-coding-agent`, or `nix profile add github:earendil-works/pi/stable`. Source: package README.
- Print mode (packaged docs `docs/cli.md` and `docs/cli-integration.md`; also https://github.com/earendil-works/pi/tree/main/packages/coding-agent/docs):
  - `-p/--print` writes only the final assistant text to stdout.
  - Non-TTY stdin or stdout selects print mode on its own. Piped stdin is prepended to the first prompt.
  - `--mode json` writes JSONL events to stdout.
  - Errors go to stderr.
  - Exit is non-zero on an `error` or `aborted` stop reason, and on a `length` stop (partial text is still printed). In JSON mode, a failed response alone does not set a non-zero exit.
  - Use `pi -p -- "{prompt}"` when the prompt may start with `-`.
- Read-only (local `pi --help` example "Read-only mode"): `--tools read,grep,find,ls`. `--tools` keeps MCP tools unless an entry starts with `mcp__`, so also pass `--no-mcp` and `--no-extensions`. For a tool-free run, use `-nt/--no-tools`.
- Model: `--model provider/id[:thinking]`, `--provider`, `--thinking`.
- Sessions: saved under `~/.pi/agent/sessions/` by default. `--no-session` makes the run ephemeral, and `--session-dir` relocates them.
- Other flags: `-nc/--no-context-files` skips AGENTS.md and CLAUDE.md. `-na/--no-approve` ignores project-local files. `--offline` skips startup network calls. No git repo needed.
- Extension-loader warnings go to stderr, not stdout.

### Kilo Code CLI
- Install: `npm install -g @kilocode/cli`, `curl -fsSL https://kilo.ai/cli/install | bash`, or `brew install Kilo-Org/tap/kilo`. The binary is `kilo`. https://kilo.ai/docs/cli and https://github.com/Kilo-Org/kilocode
- It is a fork of OpenCode. "Without `--auto`, a non-interactive run cannot prompt for approval and auto-rejects any permission request." It then exits 1 with a stderr diagnostic. Exit codes: 0, 1, 124 (timeout). https://kilo.ai/docs/cli
- `kilo run` flags (https://kilo.ai/docs/code-with-ai/platforms/cli-reference): positional `message`, `-m/--model provider/model`, `--agent`, `--format default|json`, `-f/--file`, `--auto` ("dangerous!"), `--dir`, `--variant`, `--thinking`.
- Built-in agents (https://kilo.ai/docs/code-with-ai/agents/using-agents):
  - `ask` has read-only file tools and read-only shell commands. "All write operations are blocked."
  - `plan` can write only `.kilo/plans/`.
  - Read-only shell commands still run under `ask`. To block them, add a `bash` deny rule, as in opencode (https://kilo.ai/docs/customize/agent-permissions). The exact key is UNVERIFIED.
- Whether `kilo run` reads stdin, and its stdout cleanliness: UNVERIFIED. It probably matches opencode, its upstream.

### Goose
- Install: `curl -fsSL https://github.com/aaif-goose/goose/releases/download/stable/download_cli.sh | CONFIGURE=false bash` or `brew install block-goose-cli`. https://goose-docs.ai/docs/getting-started/installation
  - The repo `block/goose` now resolves to `aaif-goose/goose`.
- `goose run` (https://goose-docs.ai/docs/guides/goose-cli-commands):
  - Input: `-t/--text`, or `-i/--instructions FILE` (`-` = stdin).
  - `-q/--quiet` prints "only the model response to stdout".
  - `--output-format text|json|stream-json`, `--provider`, `--model`, `--max-turns`.
  - `--no-session` does not create or store a session file.
  - `--with-builtin`, `--with-extension`, `--system`.
- `--no-profile`: "Don't load your default extensions, only use CLI-specified extensions." Source: `crates/goose-cli/src/cli.rs`.
- Read-only: run `--no-profile` and add no `--with-builtin developer`. The developer extension carries shell and edit. Whether built-in platform extensions still load under `--no-profile` is UNVERIFIED.
- **Chat mode is retired.** In `crates/oi-kit-provider-types/src/goose_mode.rs`, `GOOSE_MODE=chat` now loads as `approve` (test `retired_chat_mode_loads_as_approve`). Valid modes: `auto` (default), `approve`, `smart_approve`.
- Headless with `approve` or `smart_approve` **fails the run** when a tool needs approval. The error says "Approve/SmartApprove modes require an interactive terminal" (`crates/goose-cli/src/session/mod.rs`). In `auto`, every tool is allowed. So `GOOSE_MODE=approve` acts as a fail-closed guard, not a read-only mode.
- `GOOSE_DISABLE_SESSION_NAMING` skips the background naming call ("useful for CI/headless runs"). https://goose-docs.ai/docs/guides/environment-variables
- No git repo needed. Exit codes are not documented. The source calls `std::process::exit(1)` on errors.

### Cline CLI
- Install: `npm i -g cline`; authenticate with `cline auth`. https://docs.cline.bot/cline-cli/three-core-flows.md
- Reference (https://docs.cline.bot/cline-cli/cli-reference.md):
  - Positional prompt. It "Runs in yolo mode by default; pass --auto-approve false (or --act/--plan) to opt out." `--auto-approve` defaults to `true`.
  - `-p/--plan`, `--json` (JSONL; final text in `{"type":"run_result","text":…}`), `-m/--model`, `-c/--cwd`, `--config`, `-t/--timeout`, `--thinking`.
  - Errors go to stderr as `{"type":"error",…}`.
  - Headless triggers: `--json`, piped stdin, or redirected stdout.
- Read-only: **none documented**. "The CLI has no allow or deny list for shell commands." The suggested route is a `PreToolUse` hook that cancels tool calls. What plan mode allows headless, and whether it switches to act, is not documented (UNVERIFIED). Treat Cline as unsafe for read-only use without a hook.
- State lives in `~/.cline/data` (`--data-dir` or `CLINE_DATA_DIR`). Exit codes: UNVERIFIED.

### OpenHands CLI
- Install: `uv tool install openhands --python 3.12` or `curl -fsSL https://install.openhands.dev/install.sh | sh`. Source: https://github.com/OpenHands/OpenHands-CLI (README).
- The README says: "This project is no longer actively maintained", and points to Agent Canvas instead.
- Headless (https://docs.openhands.dev/openhands/usage/cli/headless.md and https://docs.openhands.dev/openhands/usage/cli/command-reference.md): `openhands --headless -t "…"` or `-f FILE`, `--json` (JSONL), `--override-with-envs` (`LLM_API_KEY`, `LLM_MODEL`, `LLM_BASE_URL`), `--exit-without-confirmation`.
- **Headless always auto-approves.** `--llm-approve` is unavailable there, and no read-only option exists. Not suitable for a read-only harness.
- Settings live in `~/.openhands/`. Exit codes and stdout chatter: UNVERIFIED.

### Gemini CLI
- Status: Google moved consumers to the Antigravity CLI. On 2026-06-18 Gemini CLI stopped serving Google AI Pro/Ultra and free individual use. It "will remain accessible via paid Gemini and Gemini Enterprise Agent Platform API keys". https://developers.googleblog.com/an-important-update-transitioning-gemini-cli-to-antigravity-cli/
- Install: `npm install -g @google/gemini-cli` or `brew install gemini-cli`. https://geminicli.com/docs/get-started/installation/
- Headless (https://geminicli.com/docs/cli/headless/):
  - Triggered by non-TTY or `-p`.
  - JSON output has `response` (the final answer), `stats` and an optional `error`.
  - Exit codes: 0, 1 (general or API), 42 (input), 53 (turn limit).
- Flags (https://geminicli.com/docs/cli/cli-reference/):
  - `-p/--prompt` is appended to stdin input and forces non-interactive mode. A positional query is interactive in a TTY.
  - `-m/--model` (default `auto`), `-o/--output-format text|json|stream-json`, `--approval-mode default|auto_edit|yolo|plan`, `-s/--sandbox`.
  - `--allowed-tools` is deprecated in favour of the policy engine.
- Read-only:
  - In non-interactive mode a policy decision of `ask_user` "is treated as `deny`" (https://geminicli.com/docs/reference/policy-engine/). So `--approval-mode default` blocks writes and shell, because both need confirmation.
  - For a hard block, add a TOML file in `~/.gemini/policies/` with `toolName = ["write_file","replace","run_shell_command"]`, `decision = "deny"`. Workspace policies are currently non-functional. No `--policy` flag is documented, only `--admin-policy`.
  - **Avoid `--approval-mode plan` headless.** Exit-plan is auto-approved non-interactively, and execution then "automatically switches to YOLO mode" (https://geminicli.com/docs/cli/plan-mode/).
- Session files and stdout chatter: UNVERIFIED.

### Aider
- Install: `python -m pip install aider-install && aider-install`, `uv tool install --force --python python3.12 --with pip aider-chat@latest`, `pipx install aider-chat`, or `curl -LsSf https://aider.chat/install.sh | sh`. https://aider.chat/docs/install.html
- One-shot (https://aider.chat/docs/scripting.html and https://aider.chat/docs/config/options.html): `--message/-m` or `--message-file/-f`, which process the reply and exit.
- Read-only:
  - `--chat-mode ask`. In ask mode aider "will discuss your code and answer questions about it, but never make changes". https://aider.chat/docs/usage/modes.html
  - Belt and braces: `--dry-run`, `--no-auto-commits`, `--no-dirty-commits`, `--no-suggest-shell-commands`, `--no-auto-lint`, `--no-auto-test`, `--no-detect-urls`.
  - Do not pass `--yes-always`.
- Files in the repo or cwd:
  - `.aider.chat.history.md` and `.aider.input.history` are written by default.
  - `.aider*` is added to `.gitignore` by default.
  - Point the history files elsewhere: `--chat-history-file`, `--input-history-file`.
  - Use `--no-gitignore` and `--no-git` (no repo lookup), or `--subtree-only`.
  - `--map-tokens 0` disables the repo map. That aider then writes no tags cache is UNVERIFIED.
  - Add `--analytics-disable`, `--no-check-update`, `--no-show-release-notes`.
- Output: text only, no JSON. The startup banner (version, model, repo) goes to stdout, so a parser must strip it. `--no-pretty --no-stream --no-fancy-input` reduce the noise. Exit codes: UNVERIFIED.
- Model: `--model`.

### Grok: two CLIs
- **Official (xAI): Grok Build**, binary `grok`. Early beta since May 2026.
  - Install: `curl -fsSL https://x.ai/cli/install.sh | bash`; npm `@xai-official/grok` per the enterprise docs. https://docs.x.ai/build/overview and https://docs.x.ai/build/enterprise
  - Headless (https://docs.x.ai/build/cli/headless-scripting and https://raw.githubusercontent.com/xai-org/grok-build/main/crates/codegen/xai-grok-pager/docs/user-guide/14-headless-mode.md):
    - Input: `-p/--single`, `--prompt-file`, `--prompt-json`. Piped stdin is **not** read as the prompt. `--verbatim` sends the prompt exactly as given.
    - `--output-format plain|json|streaming-json|streaming-messages-json`.
    - The response goes to stdout. Logs (`RUST_LOG`) and update messages go to stderr.
    - Exit codes: 0, 1, 130, 143.
    - Each `-p` call is a fresh session. Sessions are stored in `~/.grok/sessions`, with no off switch.
    - `GROK_HOME` overrides the config directory. Pass `--no-auto-update` in scripts. Auth: `GROK_CODE_XAI_API_KEY`.
  - Read-only (https://docs.x.ai/build/cli/reference and https://docs.x.ai/build/features/permissions):
    - No dedicated mode. Use `--tools "read_file,grep,list_dir"` (allowlist) or `--disallowed-tools "run_terminal_cmd"`, plus `--deny` rules. Deny beats allow, and filter names are `Bash`, `Edit`, `Read`, `Grep`, etc.
    - The enterprise docs show `--permission-mode dontAsk` (denies anything not explicitly allowed) for headless use.
    - Claude Code aliases (`--allowedTools`, `--disallowedTools`) are accepted.
    - How an unapproved tool call behaves headless without `dontAsk`: UNVERIFIED.
  - Model: `-m/--model`.
- **Community: superagent-ai/grok-cli** (npm `grok-dev`, `bun add -g grok-dev`), also binary `grok`. Its README says it is "not affiliated with, endorsed by, or sponsored by xAI". Flags: `-p/--prompt`, `-d/--directory`, `--max-tool-rounds`, `--format json`. Model is set by `GROK_MODEL`. No read-only option. https://raw.githubusercontent.com/superagent-ai/grok-cli/main/README.md
- Both install a binary named `grok`, so check which one is on PATH.

### Warp
- Install the Warp Agent CLI: `curl -fsSL https://app.warp.dev/download/agent-cli | bash` or `brew install --cask warp-agent-cli`. Legacy Oz: `brew tap warpdotdev/warp && brew install --cask oz`. https://docs.warp.dev/_llms-txt/warp-agent-cli.txt
- `warp` "starts an interactive session". There is `warp --auto-approve`, but **no one-shot or prompt flag is documented**.
- Legacy `oz agent run --prompt "…"` runs locally with the default profile and also takes `--model`, `--profile`, `-C/--cwd`. It is described as "a supported legacy interface" (https://docs.warp.dev/agents/cli/oz-cli/).
- Permissions come from execution profiles (`always_ask` / `agent_decides` / `always_allow`). "The default profile for CLI usage is broadly permissive." No read-only flag, no documented output format for `agent run`, and no documented exit codes.
- Auth: `WARP_API_KEY`.
- Not recommended for a read-only harness.

## Recommended argv templates

`{prompt}` is the prompt and `{model}` the model ID.

| Tool | argv | Read-only part |
|---|---|---|
| opencode | `opencode run --agent readonly -m {model} --archived {prompt}` | `readonly` agent denies `edit` and `shell`; no `--auto` (asks are auto-rejected) |
| Codex | `codex exec --sandbox read-only --disable shell_tool --skip-git-repo-check --ephemeral --color never -m {model} {prompt}` | `--sandbox read-only --disable shell_tool` |
| Claude Code | `claude -p --bare --tools "Read,Grep,Glob" --disallowedTools "mcp__*" --permission-mode dontAsk --no-session-persistence --output-format text --model {model} {prompt}` | `--tools`, `--disallowedTools`, `dontAsk` (`--bare` needs `ANTHROPIC_API_KEY`) |
| pi | `pi -p --no-session --tools read,grep,find,ls --no-mcp --no-extensions --no-context-files --model {model} -- {prompt}` | `--tools read,grep,find,ls --no-mcp --no-extensions` (or `--no-tools`) |
| Kilo | `kilo run --agent ask -m {model} {prompt}` | `--agent ask`; no `--auto` |
| Goose | `goose run --no-session --no-profile -q --output-format text --provider {provider} --model {model} -t {prompt}` | `--no-profile` and no `--with-builtin` (no tools); optionally `GOOSE_MODE=approve` to fail closed |
| Gemini | `gemini -p {prompt} -m {model} -o text --approval-mode default` | default approval mode (asks become deny) + deny policy TOML |
| Aider | `aider --message {prompt} --chat-mode ask --model {model} --dry-run --no-auto-commits --no-git --no-gitignore --chat-history-file /dev/null --input-history-file /dev/null --no-suggest-shell-commands --no-auto-lint --no-pretty --no-stream --analytics-disable --no-check-update` | `--chat-mode ask --dry-run --no-auto-commits` |
| Grok Build | `grok -p {prompt} -m {model} --output-format plain --no-auto-update --tools "read_file,grep,list_dir" --permission-mode dontAsk` | `--tools` allowlist + `dontAsk` (UNVERIFIED as a combination) |
| Cline | none safe; `cline --json --auto-approve false --plan {prompt}` is UNVERIFIED | no documented read-only mode |
| OpenHands | none safe; headless always auto-approves | none |
| Warp | none; `oz agent run --prompt {prompt}` (legacy, permissive) | none |
