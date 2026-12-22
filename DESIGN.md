# ay design (v0.1)

`ay` starts Claude Code against a [ay-gateway](https://github.com/tanguc/ay-gateway) with a named profile: which models fill the opus, sonnet and haiku slots, how large the compaction window is, which gateway and which account. It also manages the gateway's account credentials: logins and model aliases.

One static Go binary, macOS first. No runtime dependency besides `claude` on PATH and, for logins, the gateway binary.

## Commands

| Command | Does |
|---|---|
| `ay run <profile> [claude args...]` | build the environment, then exec `claude` (replaces the ay process) |
| `ay list` | profiles with label, main model, window, gateway, account |
| `ay shell-init [zsh\|bash]` | prints one shell function per profile, `<prefix><name>() { ay run <name> "$@"; }` |
| `ay env <profile>` | prints the environment and argv `run` would use, secrets redacted; for debugging and tests |
| `ay login <account>` | runs the gateway's login flow for that account, checks the new credential belongs to it, then applies its aliases |
| `ay fix-aliases [account...]` | rewrites model aliases, priority and weight on the accounts' credentials (all accounts when none given) |
| `ay doctor` | config valid, `claude` found, each gateway answers `/v1/models` with its key, each account has a live credential |
| `ay version` | version and commit |

Exit codes: 0 ok, 1 runtime failure, 2 bad usage or invalid config.

## Config

`$AY_CONFIG`, else `~/.config/ay/config.yaml`. Unknown keys are an error. `~` is expanded in every path.

```yaml
version: 1
shell_prefix: cc-            # shell-init function names: cc-<profile>
skip_permissions: true       # default true: adds --dangerously-skip-permissions; per-profile override

claude_models:               # versions used by account profiles and alias rewrites
  opus: claude-opus-5-5
  sonnet: claude-sonnet-5-5
  haiku: claude-haiku-5-5

gateways:
  main:                      # the default gateway is the one named "main"
    url: http://127.0.0.1:8317
    config: ~/.config/ay-gateway/config.yaml   # client key = access.api-keys[0] (legacy: api-keys[0]), read at every run
    # key_env: AY_MAIN_KEY                     # alternative to config: key from an env var
    binary: ~/.local/bin/ay-gateway            # used by login
    auth_dirs: [~/.config/ay-gateway/auth]     # where its credential files live
  client:
    url: http://127.0.0.1:8320
    config: ~/.config/ay-gateway-client/config.yaml
    binary: ~/.local/bin/ay-gateway
    auth_dirs: [~/.config/ay-gateway-client/auth]
    isolated: true           # only profiles that name it may use it; its url/config never leak into others

accounts:
  work:
    provider: claude         # claude | copilot | codex | antigravity
    gateway: main
    email: me@example.com    # claude: credential is the newest claude-*.json with this email
    fork: true               # alias fork flag: also serve the bare ids
    priority: 0
    weight: 0                # weighted round robin inside a priority tier, 0 = unset
    login_token: true        # run: give claude code the account's oauth token (claude.ai features)
    extra_aliases:           # beyond the default <model>-<account> aliases
      - {tier: opus, alias: iterm-opus, fork: false}
    pools: [team-pool]       # also serve <model>-<pool> for each pool
  copilot-client:
    provider: copilot
    gateway: client
    host: github.example.com # copilot: GHE.com tenant, default github.com
    priority: -10
    aliases:                 # copilot: explicit list, name = copilot's own model id
      - {name: claude-sonnet-5.5, alias: client-sonnet, fork: true}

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
    label: Work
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
    plugin_dirs: [~/path/plugin]
    mcp_config: ~/path/mcp.json
    disallowed_tools: [WebSearch]
    require_files: [~/path/plugin/hooks/hooks.json]   # refuse to start when missing
    banner: "Free router: variable upstream"           # printed to stderr before exec
  old-name:
    alias_of: glm            # old profile name: prints "old-name is now glm", then runs glm
```

## Run: environment rules

Ported from the zsh wrappers, each covered by a test.

1. **Models.** `ANTHROPIC_DEFAULT_OPUS_MODEL`, `_SONNET_`, `_HAIKU_` and `ANTHROPIC_MODEL` (main) are always set. `main` defaults to `opus`. `model:` fills all four.
2. **Window.** `window` is the default; `window_env` names an env var that overrides it. The value must be digits; above `max_window` it is clamped with a warning; below `window_min` or above `max_window` with `window_min` set it is an error. Sets `CLAUDE_CODE_AUTO_COMPACT_WINDOW` and `CLAUDE_AUTOCOMPACT_PCT_OVERRIDE` (`autocompact_pct`, default 80). No window configured: neither is set.
3. **[1m].** When the window is above 180000, every model id that lacks `[1m]` gets it (Claude Code caps unknown models near 180K otherwise). At or below, ids are left as written.
4. **Picker labels.** `label`/`description` fill every slot's `ANTHROPIC_DEFAULT_<TIER>_MODEL_NAME` and `_DESCRIPTION`; `names.<tier>` overrides per slot. `account_models` profiles default to `Opus 5.5 (<label>)` style names built from `claude_models`.
5. **Gateway and key.** URL = profile `gateway_url`, else its gateway's `url`. The key is read at every run (rotation needs nothing). An empty key is an error before exec, never a later 401.
6. **Isolation.** A profile on a non-isolated gateway ignores inherited `AY_GATEWAY_URL`/`AY_GATEWAY_CONFIG` that point at an isolated gateway, with a warning.
7. **Scrubbing.** The child env drops `ANTHROPIC_API_KEY`, `AY_ACCOUNT`, inherited `X-Api-Key` lines in `ANTHROPIC_CUSTOM_HEADERS` (other header lines stay), `ANTHROPIC_SMALL_FAST_MODEL` unless the profile sets `small_fast`, and `CLAUDE_CODE_OAUTH_TOKEN`/`AY_LOGIN_UNTIL` unless this run sets them, and every inherited `ANTHROPIC_DEFAULT_<SLOT>_MODEL` (with `_NAME`, `_DESCRIPTION`) for a slot the profile does not set, such as a Fable slot exported by another wrapper. The account always comes from the profile, never the environment.
8. **Account login token.** When the profile names an account with `login_token: true` and `AY_ACCOUNT_LOGIN` is not `0`: find the credential, read `access_token` and `expired` (RFC 3339). Valid and in the future: set `CLAUDE_CODE_OAUTH_TOKEN`, `AY_LOGIN_UNTIL` (epoch), put the gateway key in `ANTHROPIC_CUSTOM_HEADERS` as `X-Api-Key: <key>`, and unset `ANTHROPIC_AUTH_TOKEN`; print `<account> account login, claude.ai features until HH:MM` to stderr. Missing or expired: warn and fall back. Fallback and no-account: `ANTHROPIC_AUTH_TOKEN=<key>`.
9. **Args.** `[--dangerously-skip-permissions] [--plugin-dir d]... [--mcp-config f] [--disallowedTools=t1,t2] [--append-system-prompt p] [claude_args...] [user args...]`.

## Accounts

- **Finding a claude credential:** newest by mtime among `claude-*.json` in the gateway's `auth_dirs` whose `.email` matches case-insensitively. Copilot: newest `copilot-*.json` with matching `.github_host` (default `github.com`). Codex/antigravity: newest `<provider>-*.json`.
- **Alias rewrite (claude):** remove `priority`, `weight`, `model-aliases`; set `priority` when non-zero, `weight` when > 0; `model_aliases` = for each of opus/sonnet/haiku `{name: <id>, alias: <id>-<account>, fork}`, then `extra_aliases` (tier resolved to its id, fork default false), then `<id>-<pool>` for each pool (fork false). Copilot: `priority`, and `model_aliases` = `aliases` as written. Output key is snake case `model_aliases`.
- **Safe rewrite:** stamp = mtime + SHA-256 of `refresh_token`. Write the new JSON to a temp file in the same directory, mode 0600; rename over the original only if the stamp is unchanged, else retry once from the new file, else give up with an error naming the file. Other keys are preserved byte-for-byte in meaning (unknown fields kept).
- **Login:** marker time = now; run `<binary> -config <gateway config> <flag> -no-browser` (`-claude-login`, `-codex-login`, `-antigravity-login`, `-copilot-login -copilot-host <host>`), stdin/stdout/stderr attached. Then the account's credential must be newer than the marker. A fresh claude credential for another email: error naming its domain only (and the account tag if configured), telling the user to move that file out and retry. Success: apply aliases. An isolated gateway whose watcher drops rewritten files is out of scope for v0.1: print a hint to restart it.

## Repo layout

```
cmd/ay/            main, subcommand dispatch
internal/config/      load, validate, defaults, path expansion
internal/launch/      env + argv building (pure), exec
internal/accounts/    credential lookup, token, alias rewrite, login
internal/gateway/     key reading, /v1/models probe
testdata/             sample config and credentials (fake values only)
```

Pure functions take an injected environment, clock and filesystem root so tests need no real gateway or `claude`. Dependencies: `gopkg.in/yaml.v3` only.

## Out of scope for v0.1

Linux, Windows, installing or restarting gateways (ay-shipyard does that), telemetry, cost display, self-hosted model tunnels.
