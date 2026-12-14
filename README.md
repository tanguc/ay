# ay

`ay` starts Claude Code against a [ay-gateway](https://github.com/tanguc/ay-gateway) with a named profile: which models fill the opus, sonnet and haiku slots, how big the compaction window is, which gateway and which account. It also manages the gateway's account credentials, so logins and model aliases don't need hand-edited JSON.

macOS first. At runtime it needs `claude` on PATH and, for logins, the gateway binary.

## Install

```sh
go install github.com/tanguc/ay/cmd/ay@latest
```

## Config

`$AY_CONFIG`, else `~/.config/ay/config.yaml`. Unknown keys are rejected. For one release, `$TOSUN_CONFIG` and `~/.config/tosun/config.yaml` are still read when the new ones are missing. A short example:

```yaml
version: 1
shell_prefix: cc-

claude_models:
  opus: claude-opus-5-5
  sonnet: claude-sonnet-5-5
  haiku: claude-haiku-5-5

gateways:
  main:
    url: http://127.0.0.1:8317
    config: ~/.config/ay-gateway/config.yaml
    binary: ~/.local/bin/ay-gateway
    auth_dirs: [~/.config/ay-gateway/auth]

accounts:
  work:
    provider: claude
    gateway: main
    email: me@example.com

profiles:
  work:
    account: work
    account_models: true
  glm:
    model: zai/glm-5.2
    max_window: 950000
    window_env: CC_ZAI_WINDOW
```

[testdata/config.example.yaml](testdata/config.example.yaml) uses every key, and [DESIGN.md](DESIGN.md) describes what each one does and the rules `run` follows when it builds the environment.

## Commands

| Command | Does |
|---|---|
| `ay run <profile> [claude args...]` | build the environment, then exec `claude` |
| `ay list` | profiles with label, main model, window, gateway, account |
| `ay shell-init [zsh\|bash]` | one shell function per profile, for `eval "$(ay shell-init zsh)"` |
| `ay env <profile>` | the environment and argv `run` would use, secrets redacted |
| `ay login <account>` | gateway login for the account, then apply its aliases |
| `ay fix-aliases [account...]` | rewrite model aliases, priority and weight on credentials |
| `ay doctor` | check config, `claude`, gateways and credentials |
| `ay version` | version and commit |

Exit codes: 0 ok, 1 runtime failure, 2 bad usage or invalid config.

`AY_ACCOUNT_LOGIN=0` turns off the account login token for one run.
