# Configuration

The config is `~/.config/ay/config.yaml`, or the file `$AY_CONFIG` names. The one-command installer writes a starter one; `ay` never creates it. Unknown keys are rejected. If neither exists, `ay` still reads `~/.config/tosun/config.yaml` (or `$TOSUN_CONFIG`), its path before the project was renamed; move that file to the new path, the fallback goes away.

Profiles of keys that a [gateway gives this computer](commands.md#connecting-a-computer) are not in this file but in `~/.config/ay/synced.yaml`, which `ay` writes and reads after this one. What is here goes first. A computer that only uses such keys needs no `config.yaml`.

Accounts and their `<provider>-<name>` profiles need no hand editing: `ay login` adds them and `ay logout` removes the profile.

The [commands per model family](accounts.md#a-command-per-model-family) of an account are not in this file either: `ay` keeps what it chose in `families.yaml` next to it. Only what you change goes here, as `families` of the account, and it goes first. A top-level `families` list defines families of your own.

- [Example](#example)
- [Effort](#effort)
- [Instructions for other models](#instructions-for-other-models)
- [Permission prompts](#permission-prompts)
- [Client keys](#client-keys)
- [Management key file](#management-key-file)
- [Environment, pre commands and argument shortcuts](#environment-pre-commands-and-argument-shortcuts)
- [Picking a profile at launch](#picking-a-profile-at-launch)
- [Fable](#fable)
- [Picker names](#picker-names)

## Example

```yaml
version: 1
shell_prefix: cc-       # only for ay shell-init
# links_dir: ~/bin      # where ay links puts the ay-* commands; default: next to the ay binary
# min_claude_version: 2.1.354   # oldest Claude Code ay starts; this is the default
default: claude-work    # what plain ay runs; ay login sets it for the first Claude account

claude_models:
  opus: claude-opus-5-6
  sonnet: claude-sonnet-5-6
  haiku: claude-haiku-5-5

gateways:
  main:
    url: http://127.0.0.1:8317
    config: ~/.config/ay-gateway/config.yaml
    binary: ~/.local/bin/ay-gateway
    auth_dirs: [~/.ay-gateway]
    management_key_file: ~/.config/ay/main.management-key

accounts:            # ay login writes these
  claude-work:
    provider: claude
    gateway: main
    email: me@example.com
    org: 1a2b3c4d    # which organization of that email, a short hash
  codex-work:
    provider: codex
    gateway: main
    email: me@example.com

profiles:
  claude-work:
    account: claude-work
    account_models: true
  glm:
    model: zai/glm-5.2
    max_window: 950000
    window_env: CC_ZAI_WINDOW
```

`statusline:` is described in [statusline.md](statusline.md), `mcp:` in [mcp.md](mcp.md).

[DESIGN.md](../DESIGN.md) has an example with every key, what each one does, and the rules `ay` follows when it builds the environment for `claude`.

The `models:` of an account's profile is what `ay login` and `ay models` write: `opus` (Strong), `sonnet` (Everyday), `haiku` (Fast), an optional `fable` (Hardest), and `main`, the model Claude Code starts on. In a Claude account's profile `"{opus}"` means the entry in `claude_models`, and a plain ID such as `claude-opus-5-5` keeps that version for this account. `ay models` changes only the slots you change, and `window` when it no longer fits; comments and other keys stay.

After you change `claude_models`, `models:`, accounts or pools, run `ay fix-aliases` so the credentials match.

## Effort

`ay` starts Claude accounts on Opus with `--effort high`. It leaves the effort alone when you chose one yourself: with `/effort`, which Claude Code saves in its `settings.json`, with `effortLevel` in the project's settings, with `CLAUDE_CODE_EFFORT_LEVEL`, or with `--effort` on the command line. For another level at every start, put it on the profile:

```yaml
profiles:
  claude-work:
    claude_args: [--effort, medium]
```

## Instructions for other models

Claude models say what they do between commands. Many others run one command after another without a word, and the session looks stuck. So `ay` adds a short instruction to the system prompt when a session starts on a model that isn't Claude: say what you will do, then what you found and what comes next. `ay` has a catalog of model families with the instructions each one gets. [`ay catalog`](commands.md#the-model-catalog) shows it, and `ay env <profile>` shows what a profile gets.

In a long session a model forgets the instruction, so `ay` also adds two hooks to the session. One repeats it with each message you send. The other holds a command back when it is the second one in a row without a word: the model reads why, writes a sentence and runs it again. When that has not helped twice, commands are no longer held back. Subagents are left alone. The hooks run `ay hook` and read only the end of the session's transcript on your computer. Your own hooks stay.

GPT models get a text of their own. It asks for one sentence per group of commands instead of one per command, and it also tells the model to carry a task through to a checked result, to act on a correction at once, to send independent commands together, and to ask only for a decision or a permission that is missing. What a GPT model writes between commands counts as a sentence, also when the gateway passes it on as thinking.

On GPT models a third hook limits the summary that Claude Code writes when it compacts a long session: under 5,000 words, without pasted files or output. Without a limit these summaries can get so long that compacting takes half an hour. The limit is an instruction to the model, which may not always keep to it.

`model_instructions` changes this, at the top level or on one profile. The profile wins:

```yaml
model_instructions: true       # the catalog and the hooks; this is the default

profiles:
  glm:
    model: zai/glm-5.2
    model_instructions: false  # add nothing
  kimi:
    model: moonshotai/kimi-k3
    model_instructions: "Tell me in one sentence what you do next."   # this instead of the catalog
```

The model that counts is the one the session starts on: `main` of the profile, or `--model` when you pass it. A change with `/model` later doesn't change the instruction. A session that starts on a Claude model gets nothing, not even a text of your own; use `append_system_prompt` for that. The hooks come only with the catalog's text, not with one of your own, and not when `--settings` is a file. `-p` with `--output-format json` or `stream-json` gets nothing either, because a script reads the answer.

The instruction goes before the profile's `append_system_prompt`, with a blank line between them. When you pass `--append-system-prompt` yourself, your text comes last and the other two stay. With `--append-system-prompt-file`, Claude Code puts the file first. It doesn't take both in a session with `--remote-control`, so there `ay` leaves its instruction out.

Claude Code keeps the system prompt a conversation started with. One you continue with `-c` or `--resume` gets a changed instruction only after it is compacted.

## Permission prompts

`skip_permissions: true`, at the top level or on one profile, passes `--dangerously-skip-permissions` to `claude`: it then runs commands and edits files without asking you. The installer writes it into a new config, unless you pass it `--ask-permissions`. With `false`, or without the key, Claude Code uses its own permission mode, which may approve low-risk actions itself.

The first time prompts are off, Claude Code shows its own "Bypass Permissions mode" warning with "No, exit" preselected. Choose "Yes, I accept" to go on; `ay` does not answer it for you.

Up to ay 0.9 a config without the key had it on. The installer adds `skip_permissions: true` when it upgrades from one of those; after an upgrade by hand, add it yourself to get that back.

## Client keys

The client key is read from the gateway's own config (the first key of `access.api-keys`, or of the top-level `api-keys` list in a config older than `config-version: 8`) at every run, or from the env var named by `key_env`. A profile with `key_sha256` uses the gateway key with that SHA-256 instead, which is how account profiles carry their pin key. That one can also be under `access.managed-keys`, where the gateway keeps keys with rules. For a gateway on this machine `ay` stores no key, only its hash, except for the keys the gateway [gives this computer](commands.md#connecting-a-computer).

## A gateway on another machine

When the gateway runs elsewhere and you reach it through a tunnel, say so:

```yaml
gateways:
  main:
    url: http://127.0.0.1:8317
    remote: true
    management_key_file: ~/.config/ay/main.management-key
```

Its config, sign-ins and logs are then not on this machine, and `ay` asks its management API for what it needs. `config`, `binary` and `auth_dirs` are left out for a remote gateway even when they are still in the file, so taking the `remote` line out is enough to go back. An ay older than this setting refuses a config that has it.

At a start `ay` gets two things from the management API, in 3 seconds at most for both:

- **The account's access token**, for profiles whose account has `login_token: true`. It stays in memory and goes to Claude Code like the one of a local gateway; only the gateway renews it. When it cannot be had, `ay` says why and Claude Code runs on the gateway key, without the claude.ai features.
- **The client key.** `ay` keeps the ones it has used in `~/.config/ay/<gateway>.client-keys` (mode `0600`, only for the same `url`). A profile with `key_sha256` takes its key from there without asking. Other profiles use the gateway's first key, which can change: `ay` asks each time and uses the kept one, with a warning, when there is no answer.

What the commands do for a remote gateway:

| Command | |
|---|---|
| `ay login`, `ay logout` | sign in and out as for a local gateway. The browser comes back to this machine, where `ay` hands the answer to the gateway; the gateway gets the tokens and keeps them (see [Signing in on a remote gateway](accounts.md#signing-in-on-a-remote-gateway)) |
| `ay models`, `ay fix-aliases`, `ay key` | the same; the gateway changes the credential itself, so no token refresh is lost |
| `ay doctor` | also checks the management API. When that does not answer it says so once and leaves out the checks that need it |
| `ay logs` | shows the gateway's errors when it logs to a file (`observability.logs.logging-to-file`), else says that the log is on its machine |
| `ay upgrade` | updates what is on this machine, and says that the gateway is updated on its own |

## Management key file

`ay login`, `ay logout` and `ay doctor` talk to the gateway's management API (`/v8/management/config` and `/v0/management/plugins`) with its management key. The gateway stores only a bcrypt hash of that key, so `ay` reads the plain key from a file:

| | |
|---|---|
| where | `management_key_file:` on the gateway in your config, for example `~/.config/ay/main.management-key` (one file per gateway) |
| mode | `0600`. `ay` refuses the file if group or others have any permission bit |
| content | the plain management key on the first line, a trailing newline allowed. Anything after the first line is ignored |
| override | `AY_GATEWAY_MANAGEMENT_KEY` in the environment wins over the file, for every gateway |

The same key goes into the gateway config as `management.secret-key` (the gateway replaces it with its hash at start). The ay-shipyard installer generates it and writes both.

## Environment, pre commands and argument shortcuts

Three top-level keys cover what shell wrappers usually add around `claude`. `env` and `pre` can also go on a profile.

```yaml
env:                     # set for claude; a profile's env wins per variable
  DISABLE_TELEMETRY: "1"
  NODE_OPTIONS: null     # null unsets an inherited variable
pre:                     # run in order before claude starts, top level first
  - ~/bin/mark-terminal.sh               # a string runs with /bin/sh -c
  - [~/bin/ensure-model-server, --wait]  # a list runs as is
arg_macros:              # ay-claude-work --no-mem
  --no-mem: [--settings, '{"enabledPlugins":{"mem@example":false}}']

profiles:
  work:
    account: work
    account_models: true
    env: {TEAM: acme}
```

`env` is applied after ay drops the variables it manages, and may not name them (`ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`, the model slots, `AY_*` and the like): the config refuses to load and names the profile key to use instead. Every run also exports `AY_PROFILE` (the profile name) and `AY_LABEL` (its `label`, when set).

`pre` commands get the terminal, the same environment as `claude`, and `AY_GATEWAY_URL` set to the profile's gateway URL. The first one that exits non-zero stops the launch: `ay` prints one line and exits with that command's code. ay knows nothing about what they do.

A macro name must start with `-`. An argument that is exactly a macro name is replaced by its expansion; arguments that only contain it, expansions themselves, and everything after a bare `--` stay as typed. Only the arguments you type are expanded, not `claude_args`.

`ay env <profile> [args...]` prints all of it without starting anything: the variables `run` would change (env, `AY_*`), the argv with macros expanded, and the `pre` commands it would run.

## Picking a profile at launch

A profile with `pick` is a chooser. `ay-local` runs the command first, with the terminal on stdin and stderr and stdout captured. What it prints, trimmed, must be the name of another profile, and ay runs that profile as if you had typed its name: its own env, `pre` and models, and your claude arguments.

```yaml
profiles:
  local:
    label: Local
    pick: ~/bin/which-model-server    # a string runs with /bin/sh -c, a list runs as is
  big: {model: ...}
  small: {model: ...}
```

The command may ask questions or probe something, ay does not care how it decides. The picked profile sets `AY_PROFILE`, and `AY_PICKED_FROM` holds the chooser's name. The top-level `pre` runs once, after the pick, with the picked profile. A chooser takes `label` and `description` and nothing else, and the profile it names cannot have `pick` itself. A non-zero exit stops the launch with that code; empty or unknown output is a one-line error with exit 2.

`ay list` marks the chooser "(picks at launch)". `ay env local` runs the pick too (it should only choose, not change anything), then prints the picked profile's environment under a `# local picked big` line.

## Fable

`claude_models.fable` adds the slot `ay` shows as Hardest (fable), `ANTHROPIC_DEFAULT_FABLE_MODEL` (with `_NAME` and `_DESCRIPTION`). It is optional: without it the slot stays unset and claude accounts get no fable aliases. One account can have it on its own with `ay models <account> --fable <model>`. With it, `{fable}` works in model ids, `account_models` profiles and `ay login` profiles get the slot, `ay fix-aliases` writes `<fable id>-<account>`, and `extra_aliases` and `names` take `fable` as a tier. `model:` fills every slot, fable included.

## Picker names

A profile with an `account` gets `/model` picker names built from each model id and the profile's `label` (else the account name): `Opus 5.6 (Acme)` for `claude-opus-5-6` with `label: Acme`, `GPT-6 Luna (work)` for an account called work. `names.<tier>` replaces one of them, for the account's own command. The command of a family always shows the names of its models.
