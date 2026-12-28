# ay design (v0.1)

`ay` starts Claude Code against a [ay-gateway](https://github.com/tanguc/ay-gateway) with a named profile: which models fill the opus, sonnet, haiku and fable slots, how large the compaction window is, which gateway and which account. It also manages the gateway's account credentials: logins and model aliases.

One static Go binary, macOS first. No runtime dependency besides `claude` on PATH and, for logins, the gateway binary.

## Commands

| Command | Does |
|---|---|
| `ay` | `ay run <default profile>` |
| `ay-<name> [claude args...]`, `ay <name> ...` | when `<name>` is not a command: `ay run` on the profile it resolves to (see Names) |
| `ay run <profile> [claude args...]` | build the environment, then exec `claude` (replaces the ay process) |
| `ay default [name]` | prints `default`; with a name (resolved like `ay <name>`) writes it |
| `ay list` | profiles (plain names, the default marked) with label, main model, window, gateway, account |
| `ay links [--dry-run] [--remove] [--strict]` | one `ay-<profile>` symlink to ay per profile in the links dir (see Links) |
| `ay shell-init [zsh\|bash]` | optional: prints one shell function per profile, `<prefix><name>() { ay run <name> "$@"; }` |
| `ay env <name> [claude args...]` | resolves `<name>` like `ay <name>`, then prints what `run` would change in the environment (env:, `AY_*` included), the argv with macros expanded and the pre commands, secrets redacted; runs nothing, except the `pick` of a chooser profile |
| `ay login [account] [--provider p] [--host h] [--name n] [--gateway g] [--yes] [--no-browser] [--verbose]` | runs the gateway's login flow; for an account not in the config, asks the provider, names the account from the credential's email and writes it to the config; checks a declared account's credential belongs to it; applies its aliases, then sets up its pin key, pin, `<provider>-<name>` profile and command |
| `ay catalog [model]` | the built-in model families with their instructions, or the family and text of one model; reads no config |
| `ay models [account] [--<slot> model] [--main slot]` | shows the models of an account's profile, or changes them on the screen or with flags |
| `ay models <family command> [--<slot> model\|default] [--extra model\|none] [--name n]` | the same for the command of one model family (see Families) |
| `ay logout <account>` | removes the account's pin key, pin, profile, command and aliases; the credential and the account entry stay |
| `ay hybrid [a b...]`, `ay hybrid --remove` | profile `claude-hybrid` on a key with several Claude accounts, the next one when one is at its limit; `ay login` asks about it at the second Claude account |
| `ay key add <name> --accounts a,b`, `ay key list`, `ay key remove <name>` | client keys for apps and people: a pin over the named accounts that no profile uses; the key alone goes to stdout, once |
| `ay key pause\|resume\|renew\|limits <name>` | the rules of a client key, on gateways after 0.6 |
| `ay connect [gateway\|address] [--again] [--no-browser]` | connects this computer to a gateway with a code its person allows in the back office (see Keys from a gateway) |
| `ay sync`, `ay sync --background on\|off` | looks at the connected gateways now and says what changed; a LaunchAgent or systemd user timer that runs `ay __sync` every 2 minutes |
| `ay fix-aliases [account...]` | rewrites model aliases, priority and weight on the accounts' credentials (all accounts when none given) |
| `ay statusline [...]` | prints the status line from Claude Code's JSON on stdin; `--segment` only provider and account; the subcommands edit the `statusline` block |
| `ay mcp` | MCP server on stdin and stdout: `statusline_get`, `statusline_set`, `statusline_preview`, `status`, `accounts_list`, `doctor`, `updates_check`, `models_set`, `default_set`, `families_list`, `family_set`, `command_rename`, `sync`. Slow ones are answered on the side. `install` and `uninstall` go through the `mcp add` and `mcp remove` of claude (user scope) and codex |
| `ay doctor` | config valid, `claude` found and not older than the minimum, each gateway answers `/v1/models` with its key, each account has a live credential, pins and pinned profiles agree |
| `ay version` | version and commit |

Exit codes: 0 ok, 1 runtime failure, 2 bad usage or invalid config.

**Default profile.** Plain `ay` runs `default`; unset, the only profile named `claude-*` that has an `account` and is not an `alias_of`; with none or several it says to run `ay login` when nobody is signed in on any gateway (same test), else prints `ay list` to stdout and `no default profile; ...` to stderr and exits 2. A dash-leading first argument is an unknown flag, not a profile. `ay <name>` with a name that resolves to nothing exits 2 and lists the profiles. A profile with the name of a command is only reachable through `ay run`.

**Reserved names:** `run list shell-init env login logout fix-aliases doctor version help default links setup statusline mcp logs upgrade update uninstall models key connect disconnect sync`. A profile with such a name gets no command. An account may have one, its command is `ay-<provider>-list`.

**Names.** An account is a provider and a name. Commands spell antigravity `gemini`. Its profile is `<provider>-<name>` and its command `ay-<provider>-<name>`. Its key under `accounts:` is `<provider>-<name>` too, except for claude, where it is the bare name (the pin and the model aliases are named after the key), unless that key or its pin name is in use, the name starts with a provider, or it is `personal`, account-scope's default scope: then it is `claude-<name>`. A key that starts with its own provider loses it to give the name, so older configs need no change: a codex account keyed `work` is called `work` and gets `codex-work`.

- **`ay <name>`:** the profile `<name>`; else, for `codex`, `copilot` and `gemini`, the profile of that provider's first account (file order, accounts without a profile skipped); else the `<provider>-<name>` profiles with an account (for claude, without one too). One: it runs. Several: exit 2 with their commands.
- **`login`, `logout`, `fix-aliases`:** the account whose profile is `<name>`, else the only one called `<name>`, else exit 2 with the full names. `login codex-work` names the provider of a new account, `login codex` is `--provider codex`.

## Config

`$AY_CONFIG`, else `~/.config/ay/config.yaml`. Unknown keys are an error. `~` is expanded in every path. `ay` never creates the file (the installer writes the starter one: `claude_models`, gateways, the bare `claude` profile). Accounts and account profiles are written by `ay` itself: `ay login` adds `accounts.<account>` for a new sign-in and `profiles.claude-<account>` (and `default` when it is unset), `ay logout` removes the profile (and `default` when it named it). `ay models` changes `models` and `window` of an account profile. Those three commands, and `ay default`, are the only writers: through the YAML node tree so comments stay, checked to load before the write, replaced atomically (a symlinked config stays a symlink), and refused if the file changed meanwhile.

```yaml
version: 1
shell_prefix: cc-            # shell-init function names: cc-<profile>
links_dir: ~/.local/bin      # optional: where ay links puts ay-<name>; default: next to the ay binary
min_claude_version: 2.1.354  # optional: oldest Claude Code ay starts, X.Y.Z; default 2.1.354
default: claude-work         # profile plain ay runs, must exist; ay login and ay default write it
skip_permissions: true       # default false; true adds --dangerously-skip-permissions; per-profile override

claude_models:               # versions used by account profiles and alias rewrites
  opus: claude-opus-5-6
  sonnet: claude-sonnet-5-6
  haiku: claude-haiku-5-5
  fable: claude-fable-5-2    # optional fourth slot; unset = no fable slot, no fable aliases

env:                         # child env for every profile, after the scrub; profile env wins; null unsets
  DISABLE_TELEMETRY: "1"
pre:                         # before exec, top level first: string = /bin/sh -c, list = argv
  - ~/bin/mark-terminal.sh
arg_macros:                  # exact user args replaced by their expansion
  --no-mem: [--settings, '{"enabledPlugins":{"mem@example":false}}']

gateways:
  main:                      # the default gateway is the one named "main"
    url: http://127.0.0.1:8317
    config: ~/.config/ay-gateway/config.yaml   # client key = access.api-keys[0] (legacy: api-keys[0]), read at every run
    # key_env: AY_MAIN_KEY                     # alternative to config: key from an env var
    binary: ~/.local/bin/ay-gateway            # used by login
    auth_dirs: [~/.ay-gateway]                 # where its credential files live
    management_key_file: ~/.config/ay/main.management-key  # plain key, first line, mode 0600; login/logout/doctor
  client:
    url: http://127.0.0.1:8320
    config: ~/.config/ay-gateway-client/config.yaml
    binary: ~/.local/bin/ay-gateway
    auth_dirs: [~/.config/ay-gateway-client/auth]
    # remote: true           # it runs on another machine: config, binary and auth_dirs are not used, the management API is (see docs/configuration.md)
    isolated: true           # only profiles that name it may use it; its url/config never leak into others

accounts:                    # ay login writes provider, gateway and email; the rest is by hand
  work:
    provider: claude         # claude | copilot | codex | antigravity
    gateway: main
    email: me@example.com    # not for copilot: credential is the newest <provider>-*.json with this email (codex and antigravity without one: the newest)
    org: 1a2b3c4d            # claude and codex: hash of the organization or workspace, written by ay login
    fork: true               # alias fork flag: also serve the bare ids
    priority: 0
    weight: 0                # weighted round robin inside a priority tier, 0 = unset
    login_token: true        # run: give claude code the account's oauth token (claude.ai features)
    extra_aliases:           # beyond the default <model>-<account> aliases
      - {tier: opus, alias: iterm-opus, fork: false}
    pools: [team-pool]       # also serve <model>-<pool> for each pool
    extra_credentials: ["claude:apikey:0123abcd"]  # pin also lists these, before the login file
    shared: true             # pin sits in the extras' scope, the login goes under its shared list
  copilot-client:
    provider: copilot
    gateway: client
    host: github.example.com # copilot: GHE.com tenant, default github.com
    priority: -10
    aliases:                 # copilot: explicit list, name = copilot's own model id
      - {name: claude-sonnet-5.5, alias: client-sonnet, fork: true}
    families:                # what the user changed of the commands per model family
      gpt: {name: client-gpt, models: {opus: copilot/gpt-6-sol, main: opus, extra: copilot/gpt-5.3-codex}}

families:                    # model families of the user's own, checked before the catalog, in this order
  - {name: small, match: ["*-haiku-*", "*-luna"]}

profiles:
  claude:                    # cc-claude
    account: work            # login token source; models stay as written
    models:
      opus: "{opus}[1m]"     # {opus} {sonnet} {haiku} = claude_models
      sonnet: "{sonnet}[1m]"
      haiku: "{haiku}"
      main: "{opus}[1m]"
  claude-work:
    account: work
    account_models: true     # models become {tier}-<account> (or -<pool> with pool: x)
    label: Work              # picker names "Opus 5.6 (Work)"; also AY_LABEL
    env: {TEAM: work}
    pre: [[~/bin/ensure-model-server, --wait]]
    key_sha256: 0123...cdef  # 64 hex: use the gateway client key with this sha256 (the account's pin key)
    # key_env: AY_KEY_WORK   # read the key from this env var instead (remote gateway); must match key_sha256
  glm:
    model: zai/glm-5.2       # single model on every slot
    max_window: 950000       # highest window the model takes
    window_env: CC_ZAI_WINDOW
    label: GLM 5.2
    description: Z.ai flagship, 1M context
  codex:
    gateway_url: http://127.0.0.1:8319   # per-profile endpoint on the main gateway's key (a shim)
    models: {opus: gpt-5.6-terra, sonnet: gpt-6-luna, haiku: gpt-5.6-luna, main: gpt-6-luna}
    window: 250000
    autocompact_pct: 90
    names:                   # /model picker labels per slot
      opus: {name: GPT-5.6 Terra, description: "Codex, 272K context"}
  free:
    model: openrouter/free
    small_fast: openrouter/free
    window: 170000
    window_min: 100000
    claude_args: [--no-chrome]
    append_system_prompt: "..."
    model_instructions: false  # true (default): the catalog's text for models that are not Claude; a string: that text instead. Also at the top level
    plugin_dirs: [~/path/plugin]
    mcp_config: ~/path/mcp.json
    disallowed_tools: [WebSearch]
    require_files: [~/path/plugin/hooks/hooks.json]   # refuse to start when missing
    banner: "Free router: variable upstream"           # printed to stderr before exec
  local:
    label: Local
    pick: ~/bin/which-model-server   # prints a profile name; ay runs that one. only label and description go with it
  old-name:
    alias_of: glm            # old profile name: prints "old-name is now glm", then runs glm
```

## Run: environment rules

Ported from the zsh wrappers, each covered by a test.

1. **Models.** `ANTHROPIC_DEFAULT_OPUS_MODEL`, `_SONNET_`, `_HAIKU_` and `ANTHROPIC_MODEL` (main) are always set; `_FABLE_` when the profile has a fable model (`models.fable`, `model:`, or `account_models` with `claude_models.fable`). `main` defaults to `opus`. `model:` fills all five.
2. **Window.** `window` is the default; `window_env` names an env var that overrides it. The value must be digits; above `max_window` it is clamped with a warning; below `window_min` or above `max_window` with `window_min` set it is an error. Sets `CLAUDE_CODE_AUTO_COMPACT_WINDOW` and `CLAUDE_AUTOCOMPACT_PCT_OVERRIDE` (`autocompact_pct`, default 80). No window configured: neither is set.
3. **[1m].** When the window is above 180000, every model id that lacks `[1m]` gets it (Claude Code caps unknown models near 180K otherwise). At or below, ids are left as written.
4. **Picker labels.** `label`/`description` fill every set slot's `ANTHROPIC_DEFAULT_<TIER>_MODEL_NAME` and `_DESCRIPTION`; `names.<tier>` overrides per slot. A profile with an `account` instead gets `Opus 5.6 (<label>)` names from each slot's model id (`[1m]` dropped; `claude_models` ids for `account_models`), the label falling back to the pool, then the account name.
5. **Gateway and key.** URL = profile `gateway_url`, else its gateway's `url`. The key is the profile's `key_env` (checked against `key_sha256` when both are set), else the gateway client key whose SHA-256 is `key_sha256`, else the gateway's `key_env`, else its first client key (`access.api-keys[0]`, legacy `api-keys[0]`). It is read at every run (rotation needs nothing). An empty or missing key is an error before exec, never a later 401.
6. **Isolation.** A profile on a non-isolated gateway ignores inherited `AY_GATEWAY_URL`/`AY_GATEWAY_CONFIG` that point at an isolated gateway, with a warning.
7. **Scrubbing.** The child env drops `ANTHROPIC_API_KEY`, `AY_ACCOUNT`, inherited `X-Api-Key` lines in `ANTHROPIC_CUSTOM_HEADERS` (other header lines stay), `ANTHROPIC_SMALL_FAST_MODEL` unless the profile sets `small_fast`, `CLAUDE_CODE_OAUTH_TOKEN`/`AY_LOGIN_UNTIL` unless this run sets them, inherited `AY_PROFILE`/`AY_LABEL`, and every inherited `ANTHROPIC_DEFAULT_<SLOT>_MODEL` (with `_NAME`, `_DESCRIPTION`) for a slot the profile does not set (fable without a model, or a slot ay does not know). The account always comes from the profile, never the environment. Then `env:` is applied, top level and profile merged (profile wins, `null` deletes). `env:` may not name a variable ay sets or drops here (`ANTHROPIC_CUSTOM_HEADERS` and any `AY_*` included): the config does not load. `AY_PROFILE` is the profile name after `alias_of`, `AY_LABEL` its label when set.
8. **Account login token.** When the profile names an account with `login_token: true` and `AY_ACCOUNT_LOGIN` is not `0`: find the credential, read `access_token` and `expired` (RFC 3339). Valid and in the future: set `CLAUDE_CODE_OAUTH_TOKEN`, `AY_LOGIN_UNTIL` (epoch), put the gateway key in `ANTHROPIC_CUSTOM_HEADERS` as `X-Api-Key: <key>`, and unset `ANTHROPIC_AUTH_TOKEN`; print `<account> account login, claude.ai features until HH:MM` to stderr. Missing or expired: warn and fall back. Fallback and no-account: `ANTHROPIC_AUTH_TOKEN=<key>`.
9. **Args.** `[--dangerously-skip-permissions] [--effort high] [--plugin-dir d]... [--mcp-config f] [--disallowedTools=t1,t2] [--append-system-prompt p] [claude_args...] [user args...]`. A user arg equal to an `arg_macros` name (which must start with `-`) is replaced by its expansion; no re-expansion, no partial match, nothing after a bare `--`, `claude_args` untouched. `--effort high` is for claude accounts only, and left out when the user chose an effort: in the args, `claude_args`, `CLAUDE_CODE_EFFORT_LEVEL` or a settings file of Claude Code.
   `p` is the catalog text for the start model, then `append_system_prompt`, with a blank line between. The start model is `--model` when given (a slot name means the model in that slot), else `ANTHROPIC_MODEL`. No catalog text for the Claude family, a model Claude Code picks (`--model default`), `model_instructions: false`, `--output-format json` or `stream-json`, or a claude subcommand. Claude Code keeps only the last `--append-system-prompt`, so when `claude_args` or the user have one, ay adds none and puts all the texts in that one, theirs last. Next to `--append-system-prompt-file` Claude Code uses both since 2.1.283; with `--remote-control`, where it refuses them together, or an older `min_claude_version`, the catalog text is left out.
   Then, unless the args have `-p`/`--print` or start with a claude subcommand, ay adds its own two:
   - `--settings={"statusLine":...}` when `statusline.enabled` is not false and either no settings scope (managed, local, project, user; `CLAUDE_CONFIG_DIR` honoured) has a `statusLine`, or `statusline.replace` is true and the one found is not managed. A settings file that does not read or parse: not added. Claude Code takes one `--settings`: JSON already in the args is extended when it has no `statusLine`, a file is left alone.
   - `--mcp-config={"mcpServers":{"ay":...}}` unless `mcp: false` or `--strict-mcp-config`. Claude Code adds up every `--mcp-config`, and a server from one replaces a user-scope server of the same name (checked with 2.1.357).
   The `=` form keeps the variadic `--mcp-config` from taking the next argument.
10. **Claude version.** Before the notices and `pre`, ay finds `claude` on the child's `PATH` and compares its version with `min_claude_version` (default 2.1.354, the first with Opus 5.6 and Sonnet 5.6). Missing or older: one error with the command that fixes it, exit 1. A version that cannot be read is a warning. `claude --version` runs only when the binary changed: the last answer is in `<user cache dir>/ay/claude-version.json`, keyed on the resolved path, mtime and size. A cached version below the minimum is read again before refusing, since an update behind a launcher script leaves the script as it was. A cache that cannot be read or written is ignored. `ay doctor` skips the cache, `ay env` skips the check. Then, only when the gateway's `auth_dirs` hold no `*.json` at all, ay asks its `/v1/models` (2 seconds at most): an empty list means nobody signed in, and the launch stops with `no account is signed in; run: ay login`, exit 1. A gateway that lists models (an API key in its config) or does not answer lets the launch go on.
11. **Pre.** After the notices and before exec, the top-level `pre` then the profile's run in order with ay's stdin, stdout and stderr, the child env plus `AY_GATEWAY_URL` (the URL `ANTHROPIC_BASE_URL` gets). `AY_GATEWAY_URL` is not added to claude's env. The first non-zero exit stops the launch with one line on stderr and that exit code (127 when an argv command is not on `PATH`, 128+n for a signal). `ay env` lists them without running them.
12. **Pick.** A profile with `pick` (a string for `/bin/sh -c`, or an argv list, run like `pre`) is a chooser and may only carry `label` and `description`. `run`, `ay <name>`, plain `ay` and `env` first run the command with ay's stdin and stderr, its stdout captured, and the inherited env. The trimmed stdout must be the exact name of a profile (`alias_of` is followed) that has no `pick` itself: then ay builds that profile with the user's args as if its name had been typed, sets `AY_PICKED_FROM` to the chooser's name (an inherited one is scrubbed otherwise) and `AY_PROFILE` to the picked profile, and runs the top-level and profile `pre` once, after the pick. A non-zero exit of the command stops the launch with that code (127, 128+n as for `pre`); empty or unknown output, or a pick that names a chooser, is a usage error (exit 2). `ay env` prints `# <chooser> picked <profile>` first; `ay list` shows `(picks at launch)` in place of the model.

## Links

A profile's command is a symlink named `ay-<name>` to the ay binary. `main` looks at the basename of `argv[0]`: `ay-<name>` runs `ay <name> <args...>` (see Names; pick, pre and env as usual), never a subcommand. `ay` and any other basename is the usual command line.

| Profile | Command |
|---|---|
| any | `ay-<profile>` |
| `claude` exactly as the installer writes it | `ay-claude`, only before the first account |

- **Clashes:** names are compared without case (macOS file names), the first profile gets the command. A reserved name is never a command: `ay-list` is not made for a profile `list`. `ay links` prints a `note` for each.
- **Bare names:** `ay claude`, `codex`, `copilot` or `gemini` is a profile of the user's own with that name, else the provider's only account, else a usage error (exit 2) that lists the commands. `ay run claude` and an old `ay-claude` link do the same. `default: claude` in a config still runs that profile.
- **Older names:** ay up to 0.10 linked `claude-<x>` account profiles as `ay-<x>`. `ay links` and any `ay login` replace such a link of ours with `ay-claude-<x>`, unless a profile `<x>` uses it. Until then it runs `ay <x>`.
- **Dir:** `links_dir` (absolute or `~/`), else the directory of the running binary as started (`os.Executable`, the final symlink not followed, so a Homebrew `bin/ay` symlink keeps the commands in `bin`). A link points to `ay` relative when that dir holds this binary as `ay`, else to its absolute path.
- **Ours:** a symlink whose target's basename is `ay`, or that resolves to the running binary or to a file named `ay`. Only those are created, replaced (temp link, then rename) or removed, each checked again right before. A regular file, a directory or a link elsewhere is a conflict: skipped with a warning on stderr, exit 0, exit 1 with `--strict`. A wanted name with a non-ay file of that name in another `PATH` dir is a conflict too.
- **Sync:** `ay links` creates missing links, retargets ours, removes ours that no profile maps to; `--remove` removes all of ours; `--dry-run` prints the plan. `ay login` links the account's commands only (a conflict is a note, not an error), `ay logout` removes those left without a profile. `ay list` has a `COMMAND` column (`-` for none). `ay doctor` prints `note links:` lines for missing, stale and blocked commands and never fails on them.

## Accounts

- **Finding a claude credential:** newest by mtime among `claude-*.json` in the gateway's `auth_dirs` whose `.email` matches case-insensitively. Copilot: newest `copilot-*.json` with matching `.github_host` (default `github.com`) and, when the account has `user`, `.username`. Codex/antigravity: newest `<provider>-*.json` with a matching `.email` when the account has one, else the newest.
- **Alias rewrite (claude):** remove `priority`, `weight`, `model-aliases`; set `priority` when non-zero, `weight` when > 0; `model_aliases` = for each of opus/sonnet/haiku (and fable when `claude_models.fable` is set) `{name: <id>, alias: <id>-<account>, fork}`, the same for models only the account's profile names, then `extra_aliases` (tier resolved to its id, fork default false), then `<id>-<pool>` for each pool (fork false). Copilot: `priority`, and `model_aliases` = `aliases` as written. Output key is snake case `model_aliases`.
- **Safe rewrite:** stamp = mtime + SHA-256 of `refresh_token`. Write the new JSON to a temp file in the same directory, mode 0600; rename over the original only if the stamp is unchanged, else retry once from the new file, else give up with an error naming the file. Other keys are preserved byte-for-byte in meaning (unknown fields kept).
- **Login:** marker time = now, and the mtimes of the provider's credentials; run `<binary> -config <gateway config> <flag>` (`-claude-login`, `-codex-login`, `-antigravity-login`, `-copilot-login -copilot-host <host>`, plus `-no-browser` with `--no-browser`), stdin/stdout/stderr attached, so the gateway opens the browser. Then the account's credential must be newer than the marker and changed by this login. A fresh credential of someone else: error naming its email domain only (and the account tag if configured), telling the user to move that file out and retry. Success: apply aliases, then the models and the pin (see Models, Pins). An isolated gateway whose watcher drops rewritten files is out of scope for v0.1: print a hint to restart it.

- **New account:** `ay login` with no account, or with a name the config does not have. Provider from `--provider` (`claude`, `codex`, `copilot`, `antigravity`; `chatgpt`, `gemini`, `github` accepted) or the name, else a numbered menu on a terminal, else exit 2 before any login. Antigravity is offered and accepted only with `AY_ANTIGRAVITY_CLIENT_ID` and `AY_ANTIGRAVITY_CLIENT_SECRET` in ay's environment, which the gateway login inherits, or when the config has such an account; else exit 2 naming what is missing. Gateway from `--gateway`, else the only one, else `main`. The name, when given, is checked before the login. After the login the newest fresh `<provider>-*.json` is the account (copilot: on `--host`, default github.com, else asked); its `.email` (copilot: `.username`) is who signed in. If it belongs to a declared account of that provider on that gateway, that account is renewed (see Which account), whatever `--name` says. Otherwise the name is `--name`, else the proposal, asked as `Signed in as <email>. Account name [<proposal>]:` on a terminal without `--yes`, else taken as is. The entry `{provider, gateway, email}` (`user` instead of `email` for copilot) goes into `accounts:` (a missing block is added before `profiles:`), the config is reloaded, and the declared-account steps follow: aliases, models, pin and profile. A failure after the write leaves the entry, and `ay login <account>` finishes the job.
- **Which account:** claude and codex match on `email` and `org`, copilot on host and `user`. `org` is the first 8 hex digits of the SHA-256 of `organization_uuid` (else `account_uuid`) for claude and of `account_id` for codex, the hash the gateway puts in file names; the file name is the fallback. An account without `org` matches on email alone, so before every gateway login `ay` fills it in for the accounts of that provider, from the credential their pin lists, else from the newest one. If it cannot read the pins and the email has several organizations, it stops before the login.
- **After the login:** naming, config, aliases and pin run under an flock on the config's folder, with the config read again inside it, so two logins at once give one account.
- **Plan change (codex):** the new credential has another file name. The older ones are deleted when `account_id` and email are both identical, the gateway lists models for the new one, and no pin or `extra_credentials` still names them. Members of one workspace share `account_id`, so the email is needed.
- **Company GitHub:** a host is `github.com` or one label under `ghe.com`, the gateway's own rule. Pasted addresses are cut to the host; errors never repeat the input, which can hold a password.
- **Interactive login:** `internal/ui` holds the pages, `internal/texts` every sentence. Inline, no alternate screen; the gateway runs with `-no-browser` and `ay` opens the address itself.
- **Name proposal:** a copilot account on `acme.ghe.com` is `acme`. Otherwise domain = text after `@`; its organization label drops the TLD and a second-level `co`/`com`/`org`/`net`/`ac`/`edu`/`gov`/`ne`/`or` label under it and takes the last label left (`acme` for `acme.example`, `eu.acme.example`, `acme.co.uk`). When that label is a webmail provider (gmail, googlemail, outlook, hotmail, live, msn, icloud, me, mac, proton, protonmail, pm, yahoo, ymail, aol, gmx, mail, yandex, zoho, fastmail, hey, tuta, tutanota), the name comes from the local part without its `+tag`: its first word split on `.`, `_`, `-`, or all of it when that word is shorter than 2 characters. Otherwise it is the organization label. A copilot user name is used as is. Then lower case, every run of characters outside `a-z0-9` becomes one `-`, trimmed, cut at 40; empty falls back to `main`. While the name is a provider's, or an account of that provider or a `<provider>-<name>` profile has it, `-2`, `-3`... is appended. Typed names must match `^[a-z0-9][a-z0-9-]{0,39}$` and pass the same checks.
- **Summary:** account, provider, gateway, who signed in, and a last line `run: ay-<provider>-<name>` (the command it linked), or `run: ay <provider>-<name>` when the link could not be made, with `, or ay (the default)` after it when that is what plain ay runs. Without a profile there is no `run:` line.
- **Functions:** what a new interface needs is in `internal/accounts`, without printing or prompting: `LoginProviders` and `Available`, `ProposeName`, `CleanName`, `ValidName`, `NameTaken`, `NewKey`; `config.ProfileName` and `links.Command` name the command.

## Models

For a codex, copilot or antigravity account without a profile, login asks `GET /v8/management/credentials/models?name=<credential id>` until it lists something, 30 seconds at most: the gateway loads the new file by itself and asks some providers for their list. `/v1/models` is no use, it lists every account's models for any key.

- **Copilot:** until it has asked GitHub, the gateway lists all copilot models it was built with. A list that holds every model of `GET /v8/management/routing/model-definitions/copilot` under the same display names is taken as that, and polling goes on.
- **Choice:** per tier the first entry of a fixed order (`internal/accounts/models.go`) the list has; most entries are a family (`copilot/claude-opus-*`), which means its newest version. A tier with none takes another tier's; with no known family the newest chat model fills opus and sonnet and the newest small one haiku. main is opus, sonnet on copilot. On a terminal the user can change it before the account is written: rows strongest first, Hardest (fable), Strong (opus), Everyday (sonnet), Fast (haiku), then Starts on and Use these, each after an empty line that a low window drops. The fable row is left out when it has no model and the other slots already use every model of the account. The names are only for people (`internal/texts`); config, flags and variables keep the tier names. No chat model at all: no profile and no pin, and the text to put in the config.
- **Window:** fixed per provider (codex 250000, copilot 190000, antigravity 950000), lowered for each model in opus, sonnet, fable and main: 95000 for a copilot haiku, and 95% of the `inputTokenLimit` that `/v1beta/models` gives. The haiku slot alone does not lower it.
- **Claude accounts:** `{opus}` and the like follow `claude_models`; a plain ID is a choice for that account and gets a `<id>-<account>` alias too.
- **Without a management key** (the only account of its provider): the same choice from `/v1/models`, which is what the gateway key reaches. Not for copilot, whose built-in list could not be told from the real one.
- **Later logins** keep the profile. When the account does not list one of its models, a terminal gets the selection again with a new proposal there, anything else a note.

## Families

An account that sells models of several makers gets a profile and a command per model family. `internal/catalog` says which family a model is in, `internal/accounts/families.go` when a family gets a command and with which models, `internal/config/families.go` makes the profiles.

- **Stored in two halves.** `families.yaml`, next to `config.yaml`, has what the account listed at the last look and what ay chose. `accounts.<name>.families` in `config.yaml` has only what the user changed. So nothing ay writes can overwrite a change, a slot without one follows new models, and an older `ay` still loads the config of somebody who changed nothing. The user's half is under the account and not the profile, because a logout removes the profile. `SetFamily` copies what an account has from an alias or a merge before it changes it, so that no other account changes with it.
- **Made at each load,** not written as profiles: `load` copies the profile of the account and puts the models, window and names of the family in. The key, `label`, `env` and all other settings come from there, so a renewed key, a logout or a changed setting needs nothing for them. `loadOwn` does not have them, like the profiles of a gateway, and everything that writes `config.yaml` uses that. The order is `config.yaml`, `synced.yaml`, families: whoever has a name keeps it (`UsedBy`), and `NoFamily` says why a family has none. New accounts do not get the name of a family command either.
- **When:** `ay login` gives a command to the families with 3 models or more, when there are 2 such families, and to those of the user's own. There is no switch. A later look (`ay sync`, `ay models`, once a day in `ay __sync`) keeps the commands that are there and only chooses models again; it adds none but those of the user's own families, and none at all to an account that has none yet, so an update of `ay` brings none. No answer or an empty list changes nothing. A family without a model left goes, and is kept under `away`, so that it has its command again when a model is back. A look that began before a sign-in of another `ay` does not take its commands back. 0.25.0 could switch families off with `families: false`, `<family>: false` or `enabled` in `config.yaml`: that counts as not written, and the next change of a family takes it out.
- **Models:** the first entry of the provider's fixed order that the family has, as for an account; where that knows none, the newest of each line of the newest generation. Hardest is GPT Astra, else the same as Strong. All four slots are always set: an empty fable slot shows a row that the provider refuses. `extra` is `ANTHROPIC_CUSTOM_MODEL_OPTION`; `AY_EXTRA_MODEL` marks it as ay's, so that a session started from there drops it.
- **Refused models:** the gateway drops Copilot models with `model_picker_enabled: false` or a `policy.state` other than `enabled`, and still lists some that Copilot turns down. ay sends no test question. It reads the `cooldowns` with the reason `model_not_supported` from `GET /v8/management/credentials`, keeps them as `refused`, and starts anew at the next sign-in.
- **Default:** a family that is the default is written in `synced.yaml`, as a profile of a gateway is. It follows a new name and is dropped with the family. While `families.yaml` cannot be read, or the account lists none of its models, plain `ay` starts the account's own profile and says so; the command of a family says why it does not start.

## Pins

Every account gets its own client key and an ay-bulkhead pin, so its profile can only reach that account whatever model id Claude Code sends. ay changes the gateway only through its management API, authenticated with the plain management key: `$AY_GATEWAY_MANAGEMENT_KEY`, else the first line of the gateway's `management_key_file` (refused unless the mode allows the owner only). The gateway keeps only a bcrypt hash, so the key cannot be read back from its config.

- **Pin name:** the account key lower-cased, dots as dashes; it must fit account-scope's name rule and not be a scope name.
- **Glob:** the credential's path relative to its auth dir, glob characters escaped, so the pin matches that one file. The pin's `credentials` are the account's `extra_credentials` in order, then that glob. With `shared: true` (needs `extra_credentials`) the glob goes to the pin's `shared` instead, and the pin gets `scope:` the one scope besides `default_scope` whose globs match every extra credential (none or several stop the login); switching it off writes `scope: ""` and `shared: []`, since the PATCH merges maps. Order does not change selection: ay-bulkhead only excludes, the gateway picks by priority among what is left.
- **Scope instead of a pin:** when a scope besides `default_scope` lists the profile's `key_sha256` and its globs match the login, login writes nothing to the gateway config. Before the sign-in ay reads the scopes and refuses when a login of the account is outside, account-scope is not active, or the key or login is claimed twice. The new file is checked before aliases or config: outside, it is deleted, and so is a new file of somebody else. A login that was made on the gateway's machine (copilot on a GHE.com tenant) is never deleted. Between the gateway writing the file and ay deleting it, unlisted keys can reach it. A login in such a scope whose profile has no key gets no pin: a pin in the default scope does not reach it. Logout asks, then deletes the login file and nothing else. `internal/pins` never takes a key out of the config that a scope lists, and `ay key renew` refuses one.
- **Key:** 24 random bytes, hex. Stored only in the gateway's `access.api-keys`; the profile holds its SHA-256.
- **Keys with rules** (gateways after 0.6): a key that is paused, expires, has allowed models or limits, or was renewed with an overlap is in `access.managed-keys[].keys[].key`, tied to its pin by `name`. `ay` reads both lists (`internal/gateway/keys.go`); a 404 means there is no second one. The entry `not-a-client-key-<48 hex>` at the end of `api-keys` is a guard and never a key. A write of `api-keys` holds the plain keys and the guard, never a key with rules, which would have none there. The gateway's own key is the first plain one.
  - Login keeps such a key and writes at most the pin, with the hash of every key in the entry. When the profile's key was renewed, the profile goes on with the one that replaced it. When a new key is needed, it takes the place of the keys inside the entry, in the same PATCH as the pin, and the rules stay.
  - Logout and `ay key remove` call `DELETE /v8/management/consumers/<name>?force=true`, which removes keys, rules and pin in one write.
  - A rollback also puts the keys of that one entry back, between `api-keys` and `plugins`. Rules that changed meanwhile stay.
  - `ay key pause`, `resume` and `limits` send `PATCH consumers/<name>/rules`, `ay key renew` sends `POST consumers/<name>/key`. ay writes no rule into the config itself: the gateway moves the key between the lists and answers once it runs on the change. All of them read `GET consumers` first, and a gateway without `limits_available` in the answer is too old and gets no write: 0.6 has the key route, but no overlap. `force` is always set, after ay has said which profiles run on the key. Renew puts the new hash into every profile that had one of the pin's, and prints the key unless it is an `ay login` pin.
  - A start on a local gateway reads the state with the key, from the same file: paused, expired or replaced and ended stops before exec, an end within 7 days is a warning. On a remote gateway the key comes from the copy without a call, so the gateway's own error says it; a refused key is not copied.
- **Login, after aliases:** read `access/api-keys` (its ETag) then `plugins` from `/v8/management/config/...`. Reuse the profile's key when the gateway still has it; if the pin already lists exactly that key and those globs in that order, and account-scope is enabled and required, change nothing. Otherwise check the pin against account-scope's rules (name clashes, a key hash listed twice), then one `PATCH /v8/management/config` with `If-Match`: the key appended to `access.api-keys` (keys of an older version of this pin removed, `api-keys[0]` too when the pin lists it), `plugins.enabled: true`, `account-scope` added to `plugins.require`, and `plugins.configs.account-scope` merged with `enabled: true`, the pin, and `priority: 1` / `default_scope: personal` when missing. A 412 retries from the reads, three times at most.
- **Activation:** when account-scope was not active before, poll `GET /v0/management/plugins` for 10 seconds until it is registered and effective. If it does not come up (an ay-bulkhead older than 0.2.0 refuses pins with no other scope), PUT the old `access/api-keys` and then the old `plugins` back (a key without its pin would reach every account; one the change replaced comes back in a third write, after its pin) and fail with a hint to upgrade. A plugin that was already active keeps reporting active even when it refuses a reconfigure, which is why the rules are checked before the write.
- **Profile:** `<provider>-<name>` with `account`, `models` (claude: `{opus}`/`{sonnet}`/`{haiku}`, main `{opus}`; others: the chosen IDs, `window`, `autocompact_pct`), `key_sha256`, and `key_env: AY_KEY_<ACCOUNT>` when the gateway has no local `config`. An existing profile for the account only gets `key_sha256` (and `key_env`). A profile by that name for something else stops a claude login and is left alone for the others, with a note. A new profile becomes the `default` when that is unset and no other account has a profile. With `default` unset and exactly one `claude-*` account profile, which is what plain ay runs, that one is written instead ("default stays <name>"); else `default` stays unset.
- **First account:** pinned like the others. When it is the only account of its provider on the gateway and the gateway has no management key or no account-scope library, the pin is skipped with a notice and the profile runs on the gateway key.
- **Logout:** `PUT access/api-keys` without the pin's keys (first, so the key cannot outlive its pin unpinned), then, when no pin and no scope is left, `PUT plugins/require` without account-scope, then `PUT plugins/configs/account-scope` without the pin (and `enabled: false` when empty). Each write carries the ETag of the previous one. A key never outlives its pin: the first key goes as well when the pin lists it, and when no other client key is left nothing is written and the command fails, since an empty `api-keys` lets everyone in. Then the profile goes (only if it holds nothing but the generated keys, else it loses `key_sha256`/`key_env`), in the same edit clearing `default` when it named that profile, then the aliases.
- **Client keys:** `ay key add` uses the same write, with a pin over several accounts. `internal/pins/keys.go` classifies credentials as ay-bulkhead does (no scope claims it: the default scope; several do: nobody can use it): accounts of one other scope go in `credentials` with that `scope`, those of the default scope in `shared`, two other scopes are refused. The finished pin is checked against the sign-ins of every other account on the gateway before the write. An existing name is refused inside the ETag loop, so two runs at once cannot both win. `ay key remove` writes in the order of logout, asks again whether a profile uses the pin after a conflict, and refuses the only client key like logout.
- **Remote gateway** (`remote: true`): `accounts.Store` reads and changes credentials over `/v8/management/credentials` (list, `download`, `fields`, delete) instead of files, and `internal/gateway/remote.go` finds client keys in `access/api-keys`, then in `access/managed-keys` when a key is not in the first. The access token is never written down. Client keys are, since a start with a pin key then needs no management call for it: `~/.config/ay/<gateway>.client-keys`, only the keys asked for, bound to the gateway's `url`. All calls of a start share 3 seconds, and nothing asks again after a refused key, because the gateway bans an address after five. Sign-in: `oauth/auth-url` without `is_webui`, ay listens on the port of the `redirect_uri`, checks `state`, posts the address to `oauth/callback` and polls `oauth/status`; leaving deletes `oauth/session`.
- **Hybrid:** `ay hybrid` and the question of `ay login` go through `POST /consumers` with `order: fill-first`, not through the config, because the order is an entry of the gateway's own. Profile `claude-hybrid` has the key's hash, a `gateway` and no `account`; ay finds the consumer by that hash, so its name can differ on a gateway of several people. ay keeps neither the accounts nor their order. Logout takes the account out first and removes profile and key when one account is left.
- **Whose pin:** account-scope refuses unknown fields, so a pin cannot say who made it. It is an account's when its hash is in a profile, or when it has the account's name. `ay key add` refuses such names. Login and logout touch a pin of the account's name only when it lists the profile's key or nothing but the account's credentials.
- **Doctor:** each profile's key resolves, is in one of the two lists and is not paused, expired or within 7 days of its end; per gateway with a management key: account-scope installed and active when pins or pinned profiles exist, each pinned profile's hash is in a pin whose glob (its `shared` glob for a `shared` account) matches the account's credential and that lists every `extra_credentials` entry, or in one scope that holds the same, and every pin named after an account has a profile.

## Keys from a gateway

A gateway knows which client keys belong to a person, and gives them to that person's computers over `/v8/device`. `cmd/ay/sync.go` looks and applies, `internal/gateway/device.go` has the requests, `internal/config/synced.go` the file.

- **Files,** all below `~/.config/ay`, mode 0600, written to a temp file and renamed: `synced.yaml` (profiles with hashes, no key), `<gateway>.device-token` and `<gateway>.synced-keys` (both bound to the gateway's `url`: under another address they do not count), `sync-state.json`, `sync-said.json`. `config.yaml` is never written.
- **Precedence:** `synced.yaml` is added after `config.yaml` is loaded and valid. A profile there with the same name (without case) or the same `key_sha256` hides the synced one. Nothing in `synced.yaml` can keep the config from loading. Everything that writes `config.yaml` loads it without the synced profiles (`loadOwn`). A default that is a synced profile is written in `synced.yaml`: an older `ay` refuses a config whose default it does not know.
- **Two locks:** `sync.lock` for one look at a time, then the lock of the config folder while something is written, so an `ay login` in progress writes its profile first and the look then finds the key in use.
- **Order:** keys file with old and new keys, `synced.yaml`, commands, keys file without the old keys, state, and only then `POST /v8/device/keys/done`. A key without a usable name, value or model, or a command that could not be made, leaves the revision unconfirmed. A key that answers nothing now (no account, paused, ended) does not: it has no command until that changes, which is a new revision, and `ay list` says why.
- **What removes something:** only a 200 with a revision and a list of keys, in which the key is missing. Everything else (no answer, 404, a page of a proxy, a 401 without `signed_out`) changes no profile. Commands are removed only when an earlier look noted them as made for a synced profile, or their key goes in this look, and when they still are links to `ay`. The note has the folder of each, because two `ay`s can have one each, and is written before the command is made. Without `config.yaml` at its usual place `synced.yaml` is enough, but a `config.yaml` that is a link to a disk that is away, or an `AY_CONFIG` that is not there, is an error, and no look runs.
- **When:** at each start and `ay list`, 2 seconds at most, after which the look goes on in the background and starts within the next minute do not wait; from the status line and other commands at most once a minute, as a process of its own. 404 is asked again after a day (after 10 minutes when it gave keys before), a refused management key, `choose_person` and `too_many` after a day too. Keys that change before they are confirmed are read again at once, twice at most. A look that ran out of time does not count as one, so the process in the background asks again.
- **The token** goes to the `url` it came from only: no redirect is followed. A 401 `signed_out` removes it, and `ay` does not connect by itself again: somebody may have taken this computer away.
- **Without a question** a computer connects only where `management_key_file` is set, not with `$AY_GATEWAY_MANAGEMENT_KEY`, which would go to every gateway. A start never does that, only the look in the background and `ay sync`, with a minute of time: each try can make a computer there. When no answer came, or `ay` was ended meanwhile, it does not try again until `ay sync` or `ay connect`.
- **`ay disconnect`** removes the token first, then the profiles, the commands, the keys and the state, so it can be run again when it stopped on the way. Where the config has a management key, `sync-state.json` keeps that the user left, or the next look would connect again.
- **The key of a synced profile** goes to its gateway only: an inherited `AY_GATEWAY_URL` with another address is ignored with a warning.

## Repo layout

```
cmd/ay/            main, subcommand dispatch
internal/config/      load, validate, defaults, path expansion
internal/catalog/     model families and their instructions (catalog.yaml, embedded)
internal/launch/      env + argv building (pure), exec
internal/accounts/    credential lookup, token, alias rewrite, login
internal/gateway/     key reading, /v1/models probe, management API client
internal/statusline/  the items of the status line, finding and importing another one
internal/pins/        account-scope pins: set up, remove, inspect, client keys
internal/testmgmt/    fake management API for tests
testdata/             sample config and credentials (fake values only)
```

Pure functions take an injected environment, clock and filesystem root so tests need no real gateway or `claude`. Dependencies: `gopkg.in/yaml.v3`, and Bubble Tea with its helpers for the questions.

## Out of scope for v0.1

Linux, Windows, installing or restarting gateways (ay-shipyard does that), usage statistics, cost display, self-hosted model tunnels.
