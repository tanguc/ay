# Commands

| Command | Does |
|---|---|
| `ay` | start Claude Code on the default profile (see below) |
| `ay-<provider>-<name> [claude args...]` | start Claude Code on that account: `ay-claude-work`, `ay-codex-work -c`, `ay-copilot-work --model x` |
| `ay-<profile> [claude args...]` | start any other profile |
| `ay <name> [claude args...]` | the same as `ay-<name>`. `ay work` also works while only one account is called work; with several it lists their commands and exits 2 |
| `ay run <profile> [claude args...]` | the same with the exact profile name; build the environment, then exec `claude` |
| `ay default [name]` | show the default profile, or set it (a profile or an account name) |
| `ay list` | profiles with label, main model, window, gateway, account; the default is marked |
| `ay links [--dry-run] [--remove] [--strict]` | create, update or remove the `ay-<profile>` commands, one per profile (see [Profile commands](#profile-commands)) |
| `ay shell-init [zsh\|bash]` | optional: one shell function per profile, for `eval "$(ay shell-init zsh)"` |
| `ay env <name> [claude args...]` | the environment and argv `ay <name>` would use, secrets redacted |
| `ay login [account] [--provider p] [--host h] [--name n] [--gateway g] [--yes] [--no-browser] [--verbose]` | sign in, name the account from its email and write it to the config, then a pin key, a `<provider>-<name>` profile and its command (see [Signing in](#signing-in)) |
| `ay models [account] [--fable m] [--opus m] [--sonnet m] [--haiku m] [--main slot]` | show which models an account uses, or change them (see [Changing models](#changing-models)) |
| `ay models <family command> [--opus m] ... [--extra m] [--name n]` | change the command of one model family, such as `ay-copilot-work-gpt` (see [Commands per model family](#commands-per-model-family)) |
| `ay catalog [model]` | show the model families `ay` knows and what it adds to the system prompt for each, or the family and the text for one model (see [The model catalog](#the-model-catalog)) |
| `ay logout <account>` | remove the account's pin key, pin, profile, command and aliases (the credential stays); for an [account bound by a scope](accounts.md#accounts-bound-by-a-scope), only its login |
| `ay key add <name> --accounts a,b [--expires 2027-01-31] [--gateway g]` | make a client key that reaches only these accounts, and print it once. It works for 90 days unless you say otherwise (see [Client keys](#client-keys)) |
| `ay key list [--gateway g]` | the client keys, the accounts each one reaches and the start of its SHA-256 |
| `ay key remove <name> [--gateway g] [--yes]` | remove a client key and its pin; asks first, `--yes` skips the question |
| `ay key pause <name>`, `ay key resume <name>` | stop a client key for a while, and let it work again (see [Rules for a key](#rules-for-a-key)); a pause asks first |
| `ay key renew <name> [--overlap 7d]` | give a client key a new value and print it once; the old one works 7 more days, or as long as you say. `none` stops it at once, after a question |
| `ay key limits <name> [--per-day n] [--per-month n] [--per-minute n] [--models a,b] [--expires day]` | change what a client key may do; without flags, show its rules and what it used today |
| `ay connect [gateway] [--again] [--no-browser]` | connect this computer to a gateway, by its name in the config or its address (see [Connecting a computer](#connecting-a-computer)) |
| `ay sync` | look for new, renewed, changed and gone keys right now, and for new models of the [family commands](#commands-per-model-family), and say what changed; exits 1 when a gateway did not answer |
| `ay sync --background on\|off` | also look every 2 minutes without a session; without `on` or `off`, say whether it is on |
| `ay fix-aliases [account...]` | rewrite model aliases, priority and weight on credentials |
| `ay statusline [show\|set\|preview\|on\|off\|replace\|keep-mine\|import]` | the line at the bottom of Claude Code (see [statusline.md](statusline.md)). Without an argument it prints the line, which is how Claude Code calls it |
| `ay mcp install`, `ay mcp uninstall` | give Claude Code and Codex the [tools of `ay`](mcp.md) in sessions `ay` did not start, or take them away |
| `ay mcp` | the MCP server with these tools, on stdin and stdout; the agent starts it |
| `ay doctor` | check config, `claude`, gateways, credentials and pins |
| `ay logs [--copy] [--all] [--sent-preview]` | print versions, checks and recent errors as text to copy and paste when you ask for help (see [Asking for help](#asking-for-help)) |
| `ay upgrade [--check \| --dry-run \| --auto on\|off\|status]` | update `ay` and the other parts of AyStack you have; `ay update` is the same (see [Updating](#updating)) |
| `ay uninstall [--purge] [--dry-run] [--yes]` | remove everything the installer put on this Mac. Settings and sign-ins stay unless you add `--purge`, which asks first (`--yes` skips the question); `--dry-run` only lists what would go. What you installed or changed yourself stays |
| `ay version` | version and commit |
| `ay help`, `ay --help`, `ay -h` | print the command list to stdout |

## Signing in

On a terminal, `ay login` asks one question at a time: Up, Down or the number and Enter to choose, Left to go back, Ctrl-C to leave. It prints the sign-in link for you to copy; Enter opens it in the browser of this Mac. Over ssh Enter does nothing, and you can paste the address the browser ended on. `TERM=dumb`, a pipe or `--yes` gives plain lines instead.

| Flag | Does |
|---|---|
| `--provider p` | `claude`, `codex` or `copilot`; skips the question |
| `--host h` | with `--provider copilot`: the GitHub it is on, `github.com` or your company's `acme.ghe.com`. A copied page address works, only the host is kept |
| `--name n` | the account name; skips the question |
| `--gateway g` | the gateway, when the config has several (default `main`) |
| `--yes` | take the proposed name and models, ask nothing |
| `--no-browser` | the browser is on another machine: Enter opens nothing, and the address it ended on can be pasted |
| `--verbose` | also show what `ay` sets up: aliases, key, pin, profile, command |

After the name comes the choice of models, with a proposal that Enter accepts (see [Choosing models](accounts.md#choosing-models)).

## Changing models

`ay models work` opens the selection of `ay login` for an account you have. Without a name it takes the account plain `ay` runs. Esc leaves it as it is. Without a terminal it prints the models in use and the ones to choose from.

With flags it asks nothing:

```sh
ay models copilot-acme --opus copilot/claude-opus-5.6 --main opus
ay models copilot-acme --fable none      # no Hardest model
ay models claude-work --opus default     # back to claude_models
```

The flags are `--fable` for Hardest, `--opus` for Strong, `--sonnet` for Everyday and `--haiku` for Fast. `--main` names the slot Claude Code starts on, by the same words as the flags. A model the account does not have is refused with the list of those it has, and nothing is changed. Running sessions keep the models they started with.

### Commands per model family

An account with models of several makers has a command for each family next to its own: `ay-copilot-work-claude`, `ay-copilot-work-gpt`, `ay-copilot-work-gemini`. [accounts.md](accounts.md#a-command-per-model-family) says when `ay login` makes them. `ay models copilot-work` lists them first and asks which one to change; the row of the account opens the selection above.

```sh
ay models copilot-work                    # the account and its families
ay models copilot-work-gpt                # one family: its models, and the ones without a row
ay login copilot-work                     # make them for an account you had before
```

| Flag | Does |
|---|---|
| `--fable`, `--opus`, `--sonnet`, `--haiku` | the model of a slot; `default` goes back to what `ay` chooses, which moves to new versions |
| `--extra m` | one more row in `/model`; `none` removes it |
| `--main slot` | the slot it starts on |
| `--name n` | another name for the command, with or without `ay-` |

`copilot-work-gpt` works for a family that has another name or no command too, and so does `work-gpt` while only one account is called work.

## The model catalog

`ay` adds an [instruction](configuration.md#instructions-for-other-models) to the system prompt for models that don't say what they do. `ay catalog` lists the model families, what each one gets (`-` is nothing) and which model IDs belong to it. The first family that matches counts.

```sh
ay catalog zai/glm-5.2
```

This shows the family of one model and the exact text. Upper and lower case, the provider before the last `/` and a `[1m]` at the end make no difference. A model made from another one, such as `glm-5.3-flash-abliterated`, belongs to the family it was made from. A model in no family gets the text of the last line, `any other`.

The command shows what is built in. For a profile, with your `model_instructions`, use `ay env <profile>`.

## Client keys

Your own commands have their keys from `ay login`. For anything else that uses the gateway, such as an app, a script or another person, make one key each:

```sh
ay key add my-app --accounts work,home
```

```
key my-app added on gateway main (http://127.0.0.1:8317), key sha256 a53c4b46...
it reaches work, home and no other account
it works until the end of 2027-03-30; ay key limits my-app --expires none takes that away
This is the only time ay shows the key:
<the key>
```

A key works for 90 days, as in the back office. `--expires 2027-01-31` sets another last day, `--expires none` leaves it out.

The key goes to stdout and the rest to stderr, so `ay key add my-app --accounts work | pbcopy` copies the key alone. The gateway keeps the key in its config; `ay` stores it nowhere, and the [pin](accounts.md#pins-for-several-accounts) holds only its SHA-256. If you lose it, remove it and add it again.

Accounts have the names of `ay login`: `claude-work`, or `work` while only one account is called work. They have to be on one gateway, and signed in. A name that is in use, or that `ay login` would give the pin of an account, is refused.

`ay key list` shows the accounts each key reaches now. The pins `ay login` made are in a table of their own, with the profile that uses them. A pattern after the accounts comes from a pin you wrote yourself, or belongs to a sign-in that is gone. `ay` warns when ay-bulkhead is not active, because then nothing limits the keys.

`ay key remove my-app` asks first. Whoever uses the key is refused from then on. It does not remove a key that one of your profiles runs on: use `ay logout` for those. The key `ay login` made for [two accounts](accounts.md#a-key-for-two-claude-accounts) goes together with its profile and command. Neither command takes the gateway's only client key, because a gateway without one lets everyone in: make another key first.

These commands need the gateway's [management key](configuration.md#management-key-file) and ay-bulkhead.

### Rules for a key

The gateway has to be newer than 0.6; an older one is left as it is, and `ay` says so. The commands work for the keys of `ay login` too, under the name `ay key list` shows.

```sh
ay key pause my-app
ay key resume my-app
ay key renew my-app
ay key limits my-app --per-day 5M --per-minute 60 --models "claude-*" --expires 2027-01-31
ay key limits my-app --expires none
```

- `renew` prints the new key once. The old one works 7 more days, so you have time to replace it everywhere. `--overlap 12h` is another time, 90 days at most, and `--overlap none` stops it at once, for a key that got into the wrong hands. The new one keeps the end date. When a profile runs on the key, `ay` changes the profile to the new one, without a new sign-in, and keeps the key to itself.
- `--per-day` and `--per-month` count tokens: input, output and cache writes, in the gateway's time zone. `--per-minute` counts requests. `5M`, `250k` and `2B` are short for the full number.
- `--models` takes the names a client sends, `*` stands for any text.
- `--expires` is the last day the key works.
- `none` takes a rule away. A rule you do not name stays.

`ay` asks before something stops working at once: a pause, a new key with `--overlap none`, a list of models that leaves some out, a limit that is used up already. `--yes` skips the question; without a terminal it is needed. The gateway's first client key can have no rules, because `ay` and other tools use it as the gateway's own.

Without flags `ay key limits my-app` shows the rules:

```
key my-app on gateway main: works
  tokens per day       5,000,000  used today 1,234,567
  tokens per month     no limit   used 1,234,567
  requests per minute  60         in the last minute 3
  models               claude-*
  expires              2027-01-31 23:59
```

`ay key list` shows whether a key works, after its hash:

```
KEY     ACCOUNTS  SHA256                                                            GATEWAY
bot     work      7dd259c8... (paused)                                              main
my-app  home      a53c4b46..., 1f0e2d3c... (old key, works until 2027-01-31 18:00)  main
```

## Connecting a computer

A client key can have users: people whose computers get it from the gateway. Connect a computer once, and `ay` keeps a command there for each of your keys. It needs a gateway with a back office and people in it.

```sh
ay connect                            # the gateway in your config
ay connect https://ay.acme.example    # one that is not in it
```

`ay` prints a code and opens the back office. Sign in there, check that the code is the same, and say yes. The code works for 10 minutes. Over SSH, or with `--no-browser`, open the address yourself, on any device. `ay connect --again` connects a computer anew.

Where the config has a [`management_key_file`](configuration.md#management-key-file) for the gateway, `ay` connects by itself in the background, soon after the first start, as the gateway's owner. `ay sync` does it right away. When there are several owners, it asks you to run `ay connect`.

What happens then, without a question:

| On the gateway | Here |
|---|---|
| a key for you is new | a profile with its name, models chosen as `ay login` does, and its command: `ay-claude-gmail` for the key `claude-gmail` |
| it was renewed | the command goes on with the new key; open sessions keep the old one |
| it reaches accounts of another provider now | the models are chosen again. Any other change keeps them |
| it was taken away | the profile, the key and the command go |

`ay` looks at every start, waiting 2 seconds at most, and from the status line once a minute at most. If the gateway does not answer, everything stays as it was. For a command that is there before you start anything, turn on the background looks: `ay sync --background on` makes a LaunchAgent (`com.tanguc.ay-sync`), or a systemd user timer (`ay-sync.timer`) on Linux. `ay connect` offers it. It is never turned on without your yes, and `ay uninstall` removes it.

- **Your config goes first.** `ay` never writes these profiles into `config.yaml`. A profile there with the same name or the same `key_sha256` is used instead, and no second command is made. To choose other models for such a key, write a profile of that name with its `gateway` and `key_sha256`; [`synced.yaml`](install.md#files) has the hash.
- **Other files are left alone.** If something that is not from `ay` has the name of a command, it stays, and `ay sync` says so. `ay run <name>` starts the profile then.
- **`ay login` makes you the user** of the key it creates, on a gateway that has people, so your other computers get that account too.
- **A computer taken away** in the back office, or not used for 90 days, is not connected any more. Its commands stay, and get no changes until you run `ay connect` again.

### Disconnecting, and a gateway that moved

`ay disconnect <gateway>` removes what a gateway gave this computer: the token, the keys, their profiles and commands. It asks first; `--yes` skips that. Your `config.yaml` and files that are not from `ay` stay. It also works for a gateway that is not in your config any more; `ay doctor` names one whose keys are still here. The gateway goes on listing the computer until you take it away in the back office, under your name and Computers.

When a gateway has a new address, run `ay connect` with that. If both give keys of the same names, `ay` asks whether the new one replaces the old one. Without a terminal it keeps both, the commands stay with the old one, and it tells you to run `ay disconnect`.

## The default profile

Plain `ay` runs the profile named by `default:` in the config, or your first Claude account when that is still the installer's `claude`. Without it, `ay` runs the only `claude-<account>` profile when there is exactly one. Otherwise it prints the profile list and a hint, and exits 2. Without a config it fails with `read config`, as every command does. `ay login` sets `default:` to the profile of the first account. It never changes one that is set, and when plain `ay` was already running a profile without it, it writes that one. `ay logout` clears it when it pointed at the profile it removes. `ay default <name>` changes it by hand and keeps the comments in the file.

Exit codes: 0 ok, 1 runtime failure, 2 bad usage or invalid config.

`AY_ACCOUNT_LOGIN=0` turns off the account login token for one run.

`ay doctor` prints one `ok` or `FAIL` line each for the config, `claude`, every gateway, every account credential and every pinned profile (its key is in the gateway and is not paused, expired or within 7 days of its end, a pin lists it, the pin matches the account's credential, no pin is left without a profile), and exits 1 if any failed.

## Updating

`ay upgrade` downloads the newest [AyStack installer](https://github.com/tanguc/ay-shipyard) and runs it. It checks first that the file is complete and matches the checksum of its release. The installer then takes the place of `ay` in your terminal. It updates the parts you have, repairs older sign-ins, keeps your config and accounts, and puts the previous gateway back when the new one does not start.

`ay` passes on the choices the installer would not make by itself: another `--prefix`, the parts you left out, no background service, no `PATH` line in your startup files, no telemetry. What you built from a checkout stays as it is.

| Flag | Does |
|---|---|
| `--check` | show the installed and the newest version of every part, change nothing. Exit code 0: nothing new, 10: there is a newer version, 1: the check failed |
| `--dry-run` | run the installer with `--dry-run`: it prints what it would do and changes nothing |
| `--auto on`, `--auto off` | turn [automatic updates](#automatic-updates) on or off |
| `--auto status` | show whether they are on, the last check and the last result |

Claude Code windows that are open during an upgrade keep the old version until you close them and start `ay` again.

`ay upgrade` refuses to run when the installer did not install this `ay`, and when you built it from a checkout.

`ay doctor` and `ay logs` tell you when there is a new version. They look at GitHub once a day at most, and not at all when [error reports](#error-reports) are off.

`ay doctor` also fails when your terminal starts another `ay` than the one that gets the updates, and names both files.

The installer comes from `ay.sergentanguc.com/download`, which counts downloads with their IP address, or from GitHub when that does not answer. With error reports turned off, `ay` goes to GitHub right away.

### Automatic updates

A released `ay` that the installer put on this Mac keeps itself and the other parts up to date. When a session starts, and while its status line is on the screen, `ay` looks at GitHub for new versions, once an hour at most. If there is one, a separate process downloads the installer, checks it as `ay upgrade` does, and runs it with `--unattended`. Your session does not wait for it and nothing appears in your terminal. The process never asks for a password and never uses `sudo`.

| What happened | What you see |
|---|---|
| updated | the next start says once `ay was updated to 0.14.0`, and names the gateway and ay-bar when they were too |
| a part is in use | nothing; `ay` tries again an hour later |
| the update needs you, for example a password | the next start says once `Update ready, run ay upgrade` |
| the new version did not work | the installer puts the old one back and does not try that version again by itself; the next start says so once |
| the update failed | nothing; `ay` tries again after a day, or when there is a newer version |

`ay upgrade --auto status`, `ay doctor` and `ay logs` show the last check and the last result. An update that failed or was undone is also one of the errors in `ay logs` and in the [error reports](#error-reports), if those are on.

To turn automatic updates off, run `ay upgrade --auto off`, which creates the file `~/.config/ay/no-auto-upgrade`, or set `AY_AUTO_UPGRADE=0`. They are also off as root, when `CI` is set, and wherever `ay upgrade` refuses to run. `ay upgrade` works either way, and also tries a version again that did not work.

## Asking for help

`ay logs` prints one short report: the versions of `ay`, the gateway, ay-bulkhead, ay-bar and Claude Code, your macOS version, what `ay doctor` finds, and the errors of the last 24 hours, equal ones counted together, newest first. `--all` goes back as far as the logs do, `--copy` puts the report on the clipboard too. It works while the gateway is down or the config is broken.

The errors come from the gateway log, the installer log and the failures of `ay` itself. The report is made to be shared: `ay` keeps known words, numbers, status codes, model ids and the names of public providers, and replaces the rest. Prompts, replies, keys, email addresses, host names, IP addresses and your folder names come out as `<text>`, `<email>`, `<host>`, `<ip>` and `<x>`, your accounts as `account-1`, `account-2`. Read it before you paste it all the same.

## Error reports

A released `ay` sends new errors to `https://ay-telemetry.driftops.cloud/v1/errors`, so that we hear about a problem without a screenshot. It does so after an `ay` command failed and when `ay` starts Claude Code. The errors of a session therefore go with the next start. A separate process sends the report and ends after 3 seconds at most, so nothing waits for it. There is at most one report every 10 minutes, and the same error goes at most once a day.

A report holds:

- the random install ID from `~/.config/ay/install-id`, if the installer made one. It is the ID its install statistics use
- the versions of `ay`, the gateway, ay-bulkhead, ay-bar and Claude Code, the macOS version, and `arm64` or `amd64`
- up to 20 errors: the part it comes from, a code such as `model_not_found`, the message cleaned as in `ay logs`, how often it happened, and the first and last time

The server stores it, without a time limit, together with your IP address and the location and network looked up from that address. When the gateway log has a 400 without a reason, `ay` also runs the checks of `ay doctor` to find a model the gateway does not offer.

`ay logs --sent-preview` prints the next report as it would be sent, and sends nothing. To turn reports off, do one of these:

- set `AY_TELEMETRY=0` (or `false`, `no`, `off`)
- set `DO_NOT_TRACK=1`
- run `touch ~/.config/ay/no-telemetry`; the installer does it with `--no-telemetry`

`ay logs` works either way. An `ay` you built yourself sends nothing.

## Profile commands

Every profile can also be a command of its own: `ay links` puts one symlink per profile next to the `ay` binary (or in `links_dir`), all pointing at `ay`. Started under the name `ay-<profile>`, `ay` runs that profile, so the commands work in any shell, script or terminal profile without rc edits.

| Profile | Command |
|---|---|
| `claude-work`, written by `ay login` | `ay-claude-work` |
| `codex-work`, written by `ay login` | `ay-codex-work` |
| `copilot-work-gpt`, made by `ay login` for [one family](#commands-per-model-family) of an account | `ay-copilot-work-gpt` |
| `glm`, written by you | `ay-glm` |
| `claude` (no account), written by the installer | `ay-claude`, only while there is no account yet |

Once you have an account, every command names one: there is no `ay-claude`, `ay-codex` or `ay-copilot`. `ay claude` starts your only Claude account; with several it lists their commands and exits 2. The same goes for `codex`, `copilot` and `gemini`, and for `ay run claude`. A profile you wrote yourself under such a name, or the installer's `claude` profile once you changed it, is yours: it keeps its command and `ay claude` starts it. A profile named like an ay command (`list`, `login` and the rest) gets no command.

Older versions made `ay-<name>` for Claude accounts. The installer, `ay links`, `ay login` and the next start of a session replace those with `ay-claude-<name>`, and `ay-claude`, `ay-codex`, `ay-copilot` and `ay-gemini` with the commands of the accounts.

```sh
ay links             # create or update the links, remove the ones no profile has anymore
ay links --dry-run   # print what it would do
ay links --remove    # remove every ay-* link it made
```

`ay links` only creates, replaces or removes symlinks that point at an ay binary (this one, or any file named `ay`). A regular file or a link to anything else with the same name, in the links dir or elsewhere on `PATH` (`ay-gateway`, for example), is left alone and reported as skipped; the run still exits 0, or 1 with `--strict`. `ay login` makes the command of the profile it writes and ends with `run: ay-<provider>-<name>`, `ay logout` removes it, `ay list` shows each profile's command and `ay doctor` notes missing or stale ones.

## Shell functions

You do not need these: `ay` and the `ay-*` commands start Claude Code on their own. If you like one command per profile, `ay shell-init` prints one function per profile, named `<shell_prefix><profile>`, so `cc-glm` runs `ay run glm`. For zsh, add to `~/.zshrc` after the `PATH` line (the ay-shipyard installer does it with `--shell-functions`):

```sh
command -v ay >/dev/null && eval "$(ay shell-init zsh)"
```

Use `bash` instead of `zsh` in `~/.bashrc`. With no argument it picks the shell from `$SHELL`, bash if that ends in `bash`, else zsh. The functions are regenerated at each shell start, so after adding a profile open a new terminal. If the config is missing or invalid, every new shell prints the error and no functions are defined.
