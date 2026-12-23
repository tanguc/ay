# ay

`ay` starts Claude Code on the AI account or model you name.

Use it if you have several Claude accounts, or want Claude Code to run on models from another provider. You sign in to each account once, then type `ay work` or `ay personal`; there is no logging in and out, and two terminals can use two accounts at the same time. It works through [ay-gateway](https://github.com/tanguc/ay-gateway), a local server that holds your accounts and passes requests to them.

## Quick start

On a Mac (Apple silicon or Intel, macOS 13 or later for Claude Code):

```sh
curl -fsSL https://ay.sergentanguc.com/download | bash -s -- --components gateway,bulkhead,ay
```

This installs `ay`, the gateway it needs as a background service, and the plugin that keeps your accounts apart. It offers to install Claude Code or update it if yours is missing or too old, asks whether Claude Code may work without asking permission each time (No unless you say yes), and offers to sign you in. Leave out `-s -- --components ...` to get the menu bar app [ay-bar](https://github.com/tanguc/ay-bar) too.

Add an account whenever you like:

```sh
ay login
```

It asks which provider, opens your browser, and proposes a name taken from the email you signed in with:

```text
Which provider?
  1) Claude
  2) ChatGPT / Codex
  3) GitHub Copilot
  4) Gemini (Antigravity)
Provider [1]:
Signed in as jane@acme.example. Account name [acme]:
```

Then start Claude Code:

```sh
ay              # on your default account, the first Claude account you added
ay acme         # on the account named acme
ay acme -c      # anything after the name goes to claude
```

The installer sends install statistics that are stored with your IP address; add `--no-telemetry` to turn that off. The short link also logs the IP address of each download, whatever flags you pass. To avoid it, use `https://github.com/tanguc/ay-shipyard/releases/latest/download/install.sh` instead. The [ay-shipyard README](https://github.com/tanguc/ay-shipyard#telemetry) lists every field. To install without it, see [docs/install.md](docs/install.md).

## Everyday commands

| Command | Does |
|---|---|
| `ay` | start Claude Code on the default profile |
| `ay <name> [claude args...]` | start it on another account or profile. `ay-<name>` does the same |
| `ay list` | show your profiles, and which one is the default |
| `ay default <name>` | change the default |
| `ay login` | add an account. `ay login <name>` signs an existing one in again |
| `ay logout <name>` | remove an account's key and profile. The sign-in itself stays in `~/.ay-gateway` until you delete its file |
| `ay doctor` | check the config, Claude Code, the gateway and every account |
| `ay env <name>` | show what `ay <name>` would run, without running it |

[docs/commands.md](docs/commands.md) has the rest.

## Settings

A **profile** is what you name after `ay`: an account, or a model. `ay login` writes one per Claude account. You add others in `~/.config/ay/config.yaml`, for example to run Claude Code on a ChatGPT model:

```yaml
profiles:
  codex:
    model: <a model ID your gateway lists>
```

Now `ay codex` works; run `ay links` once if you also want the `ay-codex` command. The settings people change most:

| Setting | What it does |
|---|---|
| `default` | the profile plain `ay` runs |
| `claude_models` | the Claude model behind each of `opus`, `sonnet`, `haiku`, and optionally `fable` |
| `profiles.<name>.model` | one model for every slot of that profile |
| `profiles.<name>.label` | the name shown in Claude Code's `/model` menu |
| `skip_permissions` | `true` starts Claude Code with `--dangerously-skip-permissions`, so it runs commands and edits files without asking. Off by default |
| `env`, `pre` | environment variables, and commands to run before Claude Code starts |

The full example and every other key are in [docs/configuration.md](docs/configuration.md).

## How accounts stay apart

For each Claude account, `ay login` creates a separate client key on the gateway, and [ay-bulkhead](https://github.com/tanguc/ay-bulkhead) lets that key reach only that account. If the account hits its limit, `ay acme` stops there; it does not carry on with another account. Codex, Copilot and Gemini accounts get no key of their own. [docs/accounts.md](docs/accounts.md) describes every step.

## Update

Run the install command again. Your config and accounts stay.

## Uninstall

```sh
curl -fsSL https://ay.sergentanguc.com/download | bash -s -- uninstall
```

This removes everything the installer put on this Mac, the gateway included, and keeps your config and sign-ins. Use `uninstall --purge` to delete those too, now or later. Claude Code stays. To remove only `ay`, see [docs/install.md](docs/install.md#remove-it-by-hand).

## Troubleshooting

Run `ay doctor` first.

| You see | Fix |
|---|---|
| `ay: command not found` | add `export PATH="$HOME/.local/bin:$PATH"` to `~/.zshrc` and open a new terminal |
| `no account is signed in` | run `ay login` |
| `no default profile` | run `ay default <name>`; `ay list` shows the names |
| `Claude Code ... is too old` | run `claude update`, or `brew upgrade claude-code` if it came from Homebrew. `ay` needs 2.1.354 or later |
| `claude not found on PATH` | run the command it prints, then open a new terminal |
| `FAIL gateway main ... connection refused` | the gateway is not running: `launchctl kickstart -k gui/$(id -u)/com.tanguc.ay-gateway` |
| `ay-bulkhead ... is not installed on this gateway` | a second Claude account needs the plugin. Run the install command above again |

More messages are in [docs/troubleshooting.md](docs/troubleshooting.md).

## What it touches

`ay` works as your own user, without `sudo` or background jobs. It writes its config, a small version cache, the `ay-<name>` links, and the keys and account settings it adds to the gateway. It never edits your shell files, and stores only the hash of a client key. It sends no telemetry; its network calls go to your gateway. [docs/install.md](docs/install.md#files) lists each file.

## AyStack

ay-gateway and the tools around it, each in its own repository:

- [ay-gateway](https://github.com/tanguc/ay-gateway): one local endpoint for all your AI accounts and API keys
- [ay](https://github.com/tanguc/ay): starts Claude Code on the account or model you name, and signs accounts in
- [ay-bulkhead](https://github.com/tanguc/ay-bulkhead): gateway plugin that limits each client key to the accounts you choose
- [ay-logbook](https://github.com/tanguc/ay-logbook): optional gateway plugin that archives every request and response
- [ay-bar](https://github.com/tanguc/ay-bar): menu bar app for usage, quotas and reset times
- [ay-shipyard](https://github.com/tanguc/ay-shipyard): the installer, updater and uninstaller for all of them

## More documentation

- [docs/configuration.md](docs/configuration.md): every setting, with a full example
- [docs/accounts.md](docs/accounts.md): what login and logout change, pins, extra credentials
- [docs/commands.md](docs/commands.md): all commands, `ay-<name>` links, shell functions
- [docs/troubleshooting.md](docs/troubleshooting.md): error messages and fixes
- [docs/install.md](docs/install.md): install by hand, build, files, removal
- [DESIGN.md](DESIGN.md): how `ay` builds the environment, for contributors
