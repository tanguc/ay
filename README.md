# ay

`ay` starts Claude Code against a [ay-gateway](https://github.com/tanguc/ay-gateway) with a named profile: which models fill the opus, sonnet, haiku and fable slots, how big the compaction window is, which gateway and which account. It also manages the gateway's account credentials, so logins and model aliases don't need hand-edited JSON.

## AyStack

- **ay-gateway**: the local proxy that holds account logins and serves model requests; `ay` points Claude Code at it.
- **ay-bulkhead**: gateway plugin that seals one set of accounts off from another, so a client key only ever reaches the accounts it is pinned to.
- **ay-logbook**: gateway plugin and helpers that record every request and response to a local spool and ship it to an archive receiver.
- **aybar**: macOS menu bar app that shows Claude usage limits, read through the gateway.
- **ay CLI** (this repo): launches Claude Code with a profile and manages the gateway's account credentials.

## Quick start

With the gateway installed and running (the ay-shipyard installer does both, and writes the `ay` config):

```sh
ay login
```

It asks which provider to sign in to, opens the browser, then proposes an account name taken from the email you signed in with:

```text
Which provider?
  1) Claude
  2) ChatGPT / Codex
  3) GitHub Copilot
  4) Gemini (Antigravity)
Provider [1]:
Signed in as jane@acme.example. Account name [acme]:
...
Done.
  account    acme (claude, gateway main)
  signed in  jane@acme.example

run: ay
```

Press Enter to keep the name or type another. Then run Claude Code on that account:

```sh
ay
```

The first Claude account you sign in becomes the default profile. Plain `ay` runs it, and `ay acme` (or the `ay-acme` command `ay login` makes) runs a profile or account by name (see [Commands](#commands) and [Profile commands](#profile-commands)). No shell setup is needed; the optional [shell commands](#optional-shell-commands) are still there.

## Requirements

- macOS. Verified on macOS 26.7 (Apple silicon). Intel Macs and older macOS releases are not tested; the binary is pure Go (no cgo), so they should build, but that is unconfirmed.
- Go 1.26 or newer to build (the `go` line in `go.mod`; tested with 1.27.4). `brew install go` works. The first build downloads `gopkg.in/yaml.v3`, so it needs network once.
- Claude Code 2.1.354 or later, as `claude` on `PATH`. That's the first version with Opus 5.6 and Sonnet 5.6. Install it with `curl -fsSL https://claude.ai/install.sh | bash`, update it with `claude update`. `ay` finds it with the `PATH` it was started with and refuses to start a missing or older one; `ay doctor` reports where it is and its version. `min_claude_version` in the config sets another minimum.
- A running ay-gateway, with its config file holding at least one client key (`access.api-keys`, or the top-level `api-keys` list of an older config). `ay login` also needs the gateway binary. `ay` does not install, start or restart gateways.
- For a pin key per Claude account (see [Accounts and pins](#accounts-and-pins)): the gateway's management key in a file `ay` can read, and ay-bulkhead 0.2.0 or later on the gateway. Earlier ay-bulkhead releases refuse a config that has pins and no other scope.

## Install on macOS

The repo is private for now: both ways below need a GitHub account with access to it.

From a release (`ay_<version>_darwin_<arch>.tar.gz`, arch `aarch64` or `amd64`, with a `checksums.txt`), using an authenticated `gh`:

```sh
mkdir -p ~/.local/bin && cd "$(mktemp -d)"
arch=$(uname -m); [ "$arch" = arm64 ] && arch=aarch64; [ "$arch" = x86_64 ] && arch=amd64
gh release download -R tanguc/ay -p "ay_*_darwin_${arch}.tar.gz" -p checksums.txt
shasum -a 256 -c checksums.txt --ignore-missing
tar -xzf ay_*_darwin_${arch}.tar.gz && mv ay ~/.local/bin/ay
```

The binaries are ad-hoc signed, not notarized. `gh` downloads carry no quarantine flag, so macOS does not ask; if you downloaded the archive with a browser and macOS blocks `ay`, allow it in System Settings > Privacy & Security > Open Anyway.

Or build from a checkout. From the repo root:

```sh
mkdir -p ~/.local/bin
go build -o ~/.local/bin/ay ./cmd/ay
```

The ay-shipyard installer does either for you (`--components ay`).

Add `~/.local/bin` to `PATH` if it is not there already (macOS does not put it there by default). For zsh:

```sh
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc
```

Open a new terminal, or run `export PATH="$HOME/.local/bin:$PATH"` in the current one, then check:

```sh
ay version
```

It prints `ay <version> <commit>`. A plain `go build` shows a pseudo-version taken from git; to stamp your own, add `-ldflags "-X main.version=0.1.0 -X main.commit=$(git rev-parse --short HEAD)"`.

Alternative with `go install`, which puts the binary in `$GOBIN` (default `~/go/bin`, add that to `PATH` instead):

```sh
GOBIN=~/.local/bin go install ./cmd/ay
```

`go install github.com/tanguc/ay/cmd/ay@latest` works only with Git access to the private repo (`GOPRIVATE=github.com/tanguc/ay`).

Then write the config if the installer did not (see [Configure](#configure)), sign in with `ay login`, and check the setup:

```sh
ay list
ay doctor
```

`ay doctor` prints one `ok` or `FAIL` line each for the config, `claude`, every gateway, every account credential and every pinned profile (its key is in the gateway, a pin lists it, the pin matches the account's credential, no pin is left without a profile), and exits 1 if any failed.

### Profile commands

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

### Optional: shell commands

You do not need these: `ay`, `ay <name>` and the `ay-<name>` commands start Claude Code on their own. If you like one command per profile, `ay shell-init` prints one function per profile, named `<shell_prefix><profile>`, so `cc-glm` runs `ay run glm`. For zsh, add to `~/.zshrc` after the `PATH` line (the ay-shipyard installer does it with `--shell-functions`):

```sh
command -v ay >/dev/null && eval "$(ay shell-init zsh)"
```

Use `bash` instead of `zsh` in `~/.bashrc`. With no argument it picks the shell from `$SHELL`, bash if that ends in `bash`, else zsh. The functions are regenerated at each shell start, so after adding a profile open a new terminal. If the config is missing or invalid, every new shell prints the error and no functions are defined.

## Configure

`ay` never creates its config file: the ay-shipyard installer writes a starter one with the gateway, or you write `~/.config/ay/config.yaml` (or point `$AY_CONFIG` at another file) yourself. Without it every command except `version` and `help` exits 2 with `read config`. Accounts and their `claude-<account>` profiles need no hand editing: `ay login` adds them, `ay logout` removes the profile.

Path rules: `$AY_CONFIG`, else `~/.config/ay/config.yaml`. Unknown keys are rejected. For one release, `$TOSUN_CONFIG` and `~/.config/tosun/config.yaml` are still read when the new ones are missing. A short example:

```yaml
version: 1
shell_prefix: cc-       # only for ay shell-init
# links_dir: ~/bin      # where ay links puts the ay-<name> commands; default: next to the ay binary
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
    auth_dirs: [~/.config/ay-gateway/auth]
    management_key_file: ~/.config/ay/main.management-key

accounts:            # ay login writes these
  work:
    provider: claude
    gateway: main
    email: me@example.com

profiles:
  claude-work:
    account: work
    account_models: true
  glm:
    model: zai/glm-5.2
    max_window: 950000
    window_env: CC_ZAI_WINDOW
```

[testdata/config.example.yaml](testdata/config.example.yaml) uses every key, and [DESIGN.md](DESIGN.md) describes what each one does and the rules `run` follows when it builds the environment.

### Environment, pre commands and argument shortcuts

Three top-level keys cover what shell wrappers usually add around `claude`. `env` and `pre` can also go on a profile.

```yaml
env:                     # set for claude; a profile's env wins per variable
  DISABLE_TELEMETRY: "1"
  NODE_OPTIONS: null     # null unsets an inherited variable
pre:                     # run in order before claude starts, top level first
  - ~/bin/mark-terminal.sh               # a string runs with /bin/sh -c
  - [~/bin/ensure-model-server, --wait]  # a list runs as is
arg_macros:              # ay work --no-mem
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

### Picking a profile at launch

A profile with `pick` is a chooser. `ay local` runs the command first, with the terminal on stdin and stderr and stdout captured. What it prints, trimmed, must be the name of another profile, and ay runs that profile as if you had typed its name: its own env, `pre` and models, and your claude arguments.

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

### Fable

`claude_models.fable` adds a fourth slot, `ANTHROPIC_DEFAULT_FABLE_MODEL` (with `_NAME` and `_DESCRIPTION`). It is optional: without it the slot stays unset and claude accounts get no fable aliases. With it, `{fable}` works in model ids, `account_models` profiles and `ay login` profiles get the slot, `ay fix-aliases` writes `<fable id>-<account>`, and `extra_aliases` and `names` take `fable` as a tier. `model:` fills every slot, fable included.

### Picker names

A profile with an `account` gets `/model` picker names built from each model id and the profile's `label` (else the account name): `Opus 5.6 (Acme)` for `claude-opus-5-6` with `label: Acme`. `names.<tier>` replaces one of them.

`skip_permissions: true`, at the top level or on one profile, passes `--dangerously-skip-permissions` to `claude`: it then runs commands and edits files without asking you. It is off unless the config says so. Up to ay 0.9 a config without the key had it on; add `skip_permissions: true` to get that back.

The client key is read from the gateway's own config (the first entry of `access.api-keys`, or of the top-level `api-keys` list in a config older than `config-version: 8`) at every run, or from the env var named by `key_env`. A profile with `key_sha256` uses the gateway key with that SHA-256 instead, which is how account profiles carry their pin key. `ay` never stores a key, only its hash.

### Accounts and pins

`ay login` with no argument asks which provider to sign in to (Claude, ChatGPT/Codex, GitHub Copilot or Gemini through Antigravity, the providers the gateway has a login flag for), runs the gateway login, which opens the browser, and reads who signed in from the new credential. It then proposes an account name and waits for Enter or another name:

| Signed in as | Proposed name |
|---|---|
| a company address, `jane@acme.example` | the organization label of the domain: `acme` (also for `eu.acme.example` and `acme.co.uk`) |
| a webmail address (Gmail, Outlook, Hotmail, iCloud, Proton, Yahoo, GMX and a few others), `jane.doe@gmail.com` | the first word of the local part, `jane`; the whole local part when that word is a single letter (`j.doe` gives `j-doe`), `+tags` dropped |
| a GitHub user (Copilot), `Octo_Cat` | the user name, `octo-cat` |

Names use lower-case letters, digits and dashes, 40 characters at most. A name already used by an account (or, for Claude, by a `claude-<name>` profile) gets `-2`, `-3` and so on. A typed name must follow the same rules. If the email already belongs to an account of that provider on that gateway, `ay login` sets that account up again instead of adding a new one.

For a Claude account the whole run is:

1. Runs the gateway login and reads the email from the new credential. For an account already in the config, the credential must belong to its email. A new account is written into your config (`provider`, `gateway`, `email`), keeping its comments.
2. Writes the `<model>-<account>` aliases on the credential, for clients that cannot send a key (iTerm, for example).
3. Makes a pin: a new random client key in the gateway's `access.api-keys`, and an ay-bulkhead pin named after the account that lets that key reach only the account's credential file. It enables `account-scope` and adds it to `plugins.require` if needed. All of that goes to the gateway in one management API call, guarded by the config's ETag, so a running gateway picks it up without a restart.
4. Writes profile `claude-<account>` into your config, so `ay <account>` runs Claude Code with the pin key. When the config has no `default:` and no other `claude-<account>` profile yet, the new profile becomes the default. When there is no `default:` and exactly one other `claude-<account>` profile (what plain `ay` was running), that one is written as the default, so it stays what plain `ay` runs. Your config's comments are kept. If that profile already exists for the account, only its `key_sha256` is set.

5. Links the `ay-<account>` command (see [Profile commands](#profile-commands)).

It ends with a short summary: the account, the email and the command to run, `run: ay` when the account's profile is the default, else `run: ay-<account>` (`run: ay <account>` when the command could not be made, with the reason above it).

`ay login <name>` does the same for a name of your choice: an account already in the config logs in again as before, a new one skips the name question (and still asks the provider unless `--provider` is given). For scripts and installers, `ay login --provider claude [--name N] [--yes]` asks nothing: without a terminal the proposed name is taken, and on a terminal `--yes` takes it. Without a terminal and without `--provider`, `ay login` stops with exit 2 before any login. `--gateway` picks the gateway when the config has several (default: `main`), and `--no-browser` makes the gateway print the URL instead of opening it.

Codex, Copilot and Antigravity accounts get the account entry (Copilot accounts without an email: ay tells them apart by host) and, for Copilot, the `aliases` you list under the account (run `ay fix-aliases <account>` after adding them). They get no pin and no profile: account-scope pins and `claude-<account>` profiles are for Claude accounts.

An account can list `extra_credentials:`, credential ids or globs that ay-bulkhead matches (a Console API key entry such as `claude:apikey:<hash>`, for example). `ay login` puts them in the pin before the account's login file, so the pin key reaches them too. The pin order does not decide which credential serves a request: the gateway picks by `priority` among the credentials the pin lets through, so give the entry you want tried first the higher priority in the gateway config. After changing the list, run `ay login <account>` again; `ay doctor` fails a pin that misses one.

When the extra credentials sit in an ay-bulkhead scope of their own (Console keys no unpinned key may reach), add `shared: true` to the account. `ay login` then puts the pin in that scope and lists the account's login file under the pin's `shared` instead of `credentials`, so the pin key reaches the extra credentials and the login, while the login stays in the default scope for unpinned keys. `ay login` stops if no scope, or more than one, holds all the extra credentials. `ay doctor` checks that the pin shares the login.

Running `ay login` again reuses the key and changes nothing when everything is in place. The unpinned first key (`access.api-keys[0]`) is never touched and keeps reaching every account, as the bare `claude` profile expects.

Every Claude account gets a pin, the first one too. Otherwise the first account's profile would start reaching the second account as soon as it is added. The one exception: if the account is the only Claude account on its gateway and the gateway has no management key or no ay-bulkhead, `ay login` skips the pin, says so, and writes the profile on the gateway key. From the second account on, both are required.

If ay-bulkhead does not come up with the new config (an ay-bulkhead release that predates pins-only configs), `ay login` puts the gateway config back the way it was and tells you to upgrade ay-bulkhead.

`ay logout <account>` undoes steps 2 to 4: it removes the key, then the pin, then the profile and the aliases. When no pin and no scope is left, it takes `account-scope` out of `plugins.require` and disables it, so the gateway does not refuse to start. It leaves the credential and the `accounts.<account>` entry; delete the credential file to sign the account out of the gateway. A `claude-<account>` profile with keys of your own (a label, for example) is kept, without its `key_sha256`.

For a gateway with no local `config:` file (a remote gateway on `key_env`), the profile also gets `key_env: AY_KEY_<ACCOUNT>`: export the gateway's `access.api-keys` entry whose SHA-256 starts with the prefix `ay login` prints.

### Management key file

`ay login`, `ay logout` and `ay doctor` talk to the gateway's management API (`/v8/management/config` and `/v0/management/plugins`) with its management key. The gateway stores only a bcrypt hash of that key, so `ay` reads the plain key from a file:

| | |
|---|---|
| where | `management_key_file:` on the gateway in your config, for example `~/.config/ay/main.management-key` (one file per gateway) |
| mode | `0600`. `ay` refuses the file if group or others have any permission bit |
| content | the plain management key on the first line, a trailing newline allowed. Anything after the first line is ignored |
| override | `AY_GATEWAY_MANAGEMENT_KEY` in the environment wins over the file, for every gateway |

The same key goes into the gateway config as `management.secret-key` (the gateway replaces it with its hash at start). The ay-shipyard installer generates it and writes both.

## Commands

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

`ay help` prints the command list to stdout.

Exit codes: 0 ok, 1 runtime failure, 2 bad usage or invalid config.

`AY_ACCOUNT_LOGIN=0` turns off the account login token for one run.

## Update

Download the latest release the same way as the install, or `git pull` the checkout and rebuild with the same command. The binary is replaced in place; the config and credentials are not touched.

```sh
go build -o ~/.local/bin/ay ./cmd/ay
ay version
```

After changing `claude_models`, accounts or pools in the config, run `ay fix-aliases` so the credentials match.

If you still have `~/.config/tosun/config.yaml` (or `$TOSUN_CONFIG`) from before the rename, `ay` reads it only while `~/.config/ay/config.yaml` does not exist, and that fallback is for one release. Move it now:

```sh
mkdir -p ~/.config/ay
mv ~/.config/tosun/config.yaml ~/.config/ay/config.yaml
```

## Uninstall

What `ay` puts on the machine:

| Where | What | Written by |
|---|---|---|
| `~/.local/bin/ay` (or `$GOBIN/ay`) | the binary | you, at install |
| `~/.config/ay/config.yaml` | the config | the installer or you; `ay login` adds `accounts.<account>` entries and `claude-<account>` profiles, `ay logout` removes the profiles |
| `~/.config/ay/<gateway>.management-key` | the gateway management key | the installer, or you; `ay` only reads it |
| gateway config, through its management API | one client key and one `account-scope` pin per account, `account-scope` enabled and required | `ay login`; `ay logout` removes them |
| `~/Library/Caches/ay/claude-version.json` | the version of the last `claude` seen, so a launch doesn't run `claude --version` each time | every launch after `claude` changed; safe to delete |
| `~/.local/bin/ay-*` (next to the binary, or `links_dir`) | one symlink to `ay` per profile | `ay links` and `ay login`; `ay logout` and `ay links --remove` remove them |
| `~/.zshrc` / `~/.bashrc` | the `PATH` line, and the optional `eval "$(ay shell-init ...)"` line | you, at install; `ay` never edits rc files |
| each gateway `auth_dirs` credential | `model_aliases`, `priority`, `weight` keys | `ay login` and `ay fix-aliases` |
| `.ay-*.tmp` next to a credential | temporary copy, renamed over the credential or deleted within the same run | `ay fix-aliases`; only a crash can leave one |

`ay` creates no other files or background jobs, and does no telemetry. Its only network calls go to the configured gateway URLs: the `GET /v1/models` that `ay doctor` sends (a launch too, but only while no credential is in the auth dirs), and the management API calls of `ay login`, `ay logout` and `ay doctor`.

To remove it:

```sh
ay links --remove
rm ~/.local/bin/ay
rm -r ~/.config/ay
rm -rf ~/Library/Caches/ay
```

Delete the `ay shell-init` line, if you added it, from your rc file (and the `PATH` line if nothing else needs it), then open a new terminal.

Run `ay logout <account>` for each account first, while `ay` is still installed: it removes the pin keys and pins from the gateway and turns `account-scope` off when nothing is left.

Credentials: the files themselves belong to the gateway, and deleting them logs the account out, so leave them unless that is what you want. To take out only what `ay` added, for each credential it touched:

```sh
for f in ~/.config/ay-gateway/auth/claude-*.json; do
  jq 'del(.priority, .weight, .model_aliases, ."model-aliases")' "$f" > "$f.tmp" \
    && chmod 600 "$f.tmp" && mv "$f.tmp" "$f"
done
```

Adjust the directory and file prefix to your `auth_dirs` (`copilot-*.json` for Copilot accounts). `jq` ships with recent macOS (`/usr/bin/jq` on macOS 26). `ay` replaced any `priority` or `weight` that was already on the file, and that earlier value is not recoverable from `ay`; set it again by hand if you had one. The gateway may need a restart to drop the aliases.

## Permissions and sudo

None. Install, update, run and uninstall all work as your own user, in your home directory, with no `sudo`. `ay` reads and writes only the paths named in your config, and its only network calls go to the configured gateway URLs. Credential files are rewritten with mode 0600.

## Troubleshooting

| You see | Cause and fix |
|---|---|
| `ay: command not found` | `~/.local/bin` is not on `PATH`. Add the `PATH` line from the install steps and open a new terminal. |
| `ay: read config: open .../config.yaml: no such file or directory` (exit 2) | No config yet. Write `~/.config/ay/config.yaml`, or set `AY_CONFIG`. `ay` never creates one. |
| `ay: config: yaml: unmarshal errors: ... field X not found` (exit 2) | Unknown or misspelled key. Unknown keys are rejected. |
| `ay: unknown profile or command "x"` (exit 2) | Not a command, and neither `x` nor `claude-x` is in `profiles`. `ay list` shows the names. |
| `ay: no account is signed in; run: ay login` (exit 1) | The gateway has no credential and serves no model yet. Run `ay login`. |
| `ay: no default profile; ...` (exit 2) | Plain `ay` with no `default:` and not exactly one `claude-<account>` profile. Run `ay default <name>`. |
| `ay: claude not found on PATH; install Claude Code with: ...` (exit 1) | Run the command it prints, then open a new terminal. If `claude` is already in `~/.local/bin`, the message says to add that directory to `PATH` instead. |
| `ay: Claude Code 2.1.300 is too old, ay needs 2.1.354 or later` (exit 1) | Run `claude update`. A Homebrew install isn't updated by that command: use `brew upgrade claude-code`. If the newest version you can get is still older, set `min_claude_version` in the config. |
| `warning: cannot tell the Claude Code version` | `claude --version` failed or printed no `X.Y.Z`. `ay` starts it anyway. |
| `ay: gateway main: read gateway config: open ...` (exit 1) | The gateway's `config:` path in your config does not exist. |
| `ay: gateway main: empty client key (... access.api-keys)` (exit 1) | The gateway config has no client key under `access.api-keys`. Add one, or use `key_env`. |
| `FAIL gateway main ...: connection refused` in `ay doctor` | The gateway is not running at that `url`. Start it; `ay` does not. |
| `warning: work account login unavailable (no credential), using the gateway key` | No credential for that account yet. Run `ay login work`. The run continues on the gateway key without claude.ai features. |
| `work: no credential found` from `ay fix-aliases`, or `FAIL account work` | No `claude-*.json` with that `email` in the gateway's `auth_dirs`. Check `email:` and `auth_dirs:`, then `ay login work`. |
| `ay: gateway login: fork/exec ...: no such file or directory` | The gateway's `binary:` path is wrong. |
| `ay: ay login asks for the provider on a terminal; without one, pass --provider ...` (exit 2) | `ay login` ran from a script or a pipe. Add `--provider claude` (or `codex`, `copilot`, `antigravity`). |
| `ay: jane@acme.example is already account acme; run ay login acme` | You asked for a new name, but that sign-in is an account you already have. Run `ay login acme`. |
| `ay: the new claude credential belongs to an account at @domain ...` | The browser was signed in to a different account. Move that `claude-*.json` out of the auth dir, sign in to the right one, rerun `ay login`. |
| `ay: gateway main: no management key (set management_key_file ...)` | A second Claude account needs a pin, and the gateway has no management key `ay` can read. Write it to a 0600 file and set `management_key_file:` (see [Management key file](#management-key-file)). |
| `management key file ... is mode 0644, want 0600` | `chmod 600` the file. |
| `management API refused the key (401 Unauthorized)` | The key in the file is not the gateway's `management.secret-key`. Five wrong tries ban the address for 30 minutes. |
| `ay-bulkhead (plugin account-scope) is not installed on this gateway` | A second Claude account needs ay-bulkhead. Install it (ay-shipyard `--components bulkhead`), then rerun `ay login`. |
| `account-scope did not become active with the pin, the change was rolled back` | Usually an ay-bulkhead release that predates pins-only configs. Upgrade it, restart the gateway, rerun `ay login`. `grep account-scope` in the gateway log has the reason. |
| `profile claude-work exists and is not for account work` | You have a profile by that name for something else. Rename it, then rerun `ay login`. |
| `profile claude-work: no client key with key_sha256 ...` | The pin key is gone from the gateway config. Rerun `ay login work`. |
| `go install ...@latest` fails with `could not read Username` | The repo is private. Set `GOPRIVATE=github.com/tanguc/ay` with Git access to it, or use a release or a checkout. |

## Build and test

```sh
go vet ./...
go test -race ./...
```

The tests run against temp directories and loopback `httptest` servers (one fakes the gateway's management API), with the exec step stubbed: no real `claude`, no real gateway, no network beyond loopback, and they never read your `~/.config`. They take about 20 seconds.

Layout: `cmd/ay` (commands), `internal/config`, `internal/launch`, `internal/accounts`, `internal/gateway`, `internal/pins`, `internal/testmgmt` (the fake management API), `testdata/` (an example config using every key). [DESIGN.md](DESIGN.md) is the contract.
