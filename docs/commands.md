# Commands

| Command | Does |
|---|---|
| `ay` | start Claude Code on the default profile (see below) |
| `ay <name> [claude args...]` | start Claude Code with the profile `<name>`, else `claude-<name>`: `ay acme`, `ay acme -c`, `ay acme --model x` |
| `ay run <profile> [claude args...]` | the same with the exact profile name; build the environment, then exec `claude` |
| `ay default [name]` | show the default profile, or set it (a profile or an account name) |
| `ay list` | profiles with label, main model, window, gateway, account; the default is marked |
| `ay links [--dry-run] [--remove] [--strict]` | create, update or remove the `ay-<name>` commands, one per profile (see [Profile commands](#profile-commands)) |
| `ay shell-init [zsh\|bash]` | optional: one shell function per profile, for `eval "$(ay shell-init zsh)"` |
| `ay env <name> [claude args...]` | the environment and argv `ay <name>` would use (the profile `<name>`, else `claude-<name>`), secrets redacted |
| `ay login [account] [--provider p] [--name n] [--gateway g] [--yes] [--no-browser]` | sign in, name the account from its email and write it to the config, then aliases, and for Claude a pin key and a `claude-<account>` profile |
| `ay logout <account>` | remove the account's pin key, pin, profile and aliases (the credential stays) |
| `ay fix-aliases [account...]` | rewrite model aliases, priority and weight on credentials |
| `ay doctor` | check config, `claude`, gateways, credentials and pins |
| `ay version` | version and commit |
| `ay help`, `ay --help`, `ay -h` | print the command list to stdout |

Plain `ay` runs the profile named by `default:` in the config. Without it, `ay` runs the only `claude-<account>` profile when there is exactly one. Otherwise it prints the profile list and a hint, and exits 2. Without a config it fails with `read config`, as every command does. `ay login` sets `default:` to the `claude-<account>` profile it writes only when none is set and no other `claude-<account>` profile exists (with exactly one other, it writes that one, so plain `ay` keeps running it), and `ay logout` clears it when it pointed at the profile it removes. `ay default <name>` changes it by hand and keeps the comments in the file.

Account names cannot be a command name (`run`, `list`, `shell-init`, `env`, `login`, `logout`, `fix-aliases`, `doctor`, `version`, `help`, `default`, `links`), since `ay <name>` would run the command instead. `ay login` refuses such a name and proposes `<name>-2` instead.

Exit codes: 0 ok, 1 runtime failure, 2 bad usage or invalid config.

`AY_ACCOUNT_LOGIN=0` turns off the account login token for one run.

`ay doctor` prints one `ok` or `FAIL` line each for the config, `claude`, every gateway, every account credential and every pinned profile (its key is in the gateway, a pin lists it, the pin matches the account's credential, no pin is left without a profile), and exits 1 if any failed.

## Profile commands

Every profile can also be a command of its own: `ay links` puts one symlink per profile next to the `ay` binary (or in `links_dir`), all pointing at `ay`. Started under the name `ay-<name>`, `ay` behaves as `ay <name>`, so the commands work in any shell, script or terminal profile without rc edits.

| Profile | Command | Same as |
|---|---|---|
| `claude-gmail` (an account profile) | `ay-gmail` | `ay gmail` |
| `claude-acme-fable` (an account profile) | `ay-acme-fable` | `ay acme-fable` |
| `codex` | `ay-codex` | `ay codex` |
| `claude` (no account) | `ay-claude` | `ay claude` |

A `claude-<x>` profile with an `account` gets `ay-<x>`, any other profile `ay-<profile>`. When two profiles would get the same command, the one whose name is not shortened wins and the other keeps its full name (`ay-claude-gmail`); `ay links` says so. A profile named like an ay command (`list`, `login` and the rest) gets no command.

```sh
ay links             # create or update the links, remove the ones no profile has anymore
ay links --dry-run   # print what it would do
ay links --remove    # remove every ay-* link it made
```

`ay links` only creates, replaces or removes symlinks that point at an ay binary (this one, or any file named `ay`). A regular file or a link to anything else with the same name, in the links dir or elsewhere on `PATH` (`ay-gateway`, for example), is left alone and reported as skipped; the run still exits 0, or 1 with `--strict`. `ay login` makes the command of the profile it writes and ends with `run: ay-<account>`, `ay logout` removes it, `ay list` shows each profile's command and `ay doctor` notes missing or stale ones.

## Shell functions

You do not need these: `ay`, `ay <name>` and the `ay-<name>` commands start Claude Code on their own. If you like one command per profile, `ay shell-init` prints one function per profile, named `<shell_prefix><profile>`, so `cc-glm` runs `ay run glm`. For zsh, add to `~/.zshrc` after the `PATH` line (the ay-shipyard installer does it with `--shell-functions`):

```sh
command -v ay >/dev/null && eval "$(ay shell-init zsh)"
```

Use `bash` instead of `zsh` in `~/.bashrc`. With no argument it picks the shell from `$SHELL`, bash if that ends in `bash`, else zsh. The functions are regenerated at each shell start, so after adding a profile open a new terminal. If the config is missing or invalid, every new shell prints the error and no functions are defined.
