# Install by hand, files and removal

The [one-command installer](../README.md#quick-start) sets up `ay`, its config and the gateway together. Use this page to install only `ay` for a gateway you already run, or to build it.

## What it needs

- macOS 12 or later. Checked on Apple silicon; Intel builds are published but not tested.
- Claude Code 2.1.354 or later, as `claude` on `PATH`. That's the first version with Opus 5.6 and Sonnet 5.6. Install it with `curl -fsSL https://claude.ai/install.sh | bash`, update it with `claude update`. `ay` refuses to start a missing or older one. `min_claude_version` in the config sets another minimum.
- A running [ay-gateway](https://github.com/tanguc/ay-gateway) whose config file holds at least one client key (`access.api-keys`, or the top-level `api-keys` list of an older config). `ay login` also needs the gateway binary. `ay` does not install, start or restart gateways.
- For a key per Claude account: the gateway's management key in a [file `ay` can read](configuration.md#management-key-file), and ay-bulkhead 0.2.0 or later on the gateway.

## Install by hand

From the latest release:

```sh
mkdir -p ~/.local/bin && cd "$(mktemp -d)"
URL=https://github.com/tanguc/ay/releases/latest/download
ARCH=$(uname -m | sed 's/arm64/aarch64/; s/x86_64/amd64/')
curl -fsSLO "$URL/checksums.txt"
FILE=$(awk '{print $2}' checksums.txt | grep "_darwin_$ARCH.tar.gz$")
curl -fsSLO "$URL/$FILE"
grep "$FILE" checksums.txt | shasum -a 256 -c -     # must say OK
tar -xzf "$FILE" ay && mv ay ~/.local/bin/ay
```

The binary is ad-hoc signed, not notarized. A download made with `curl` runs as is. If you used a browser and macOS blocks `ay`, allow it in System Settings, Privacy & Security, Open Anyway.

With Go 1.26 or newer (the `go` line in `go.mod`):

```sh
GOBIN=~/.local/bin go install github.com/tanguc/ay/cmd/ay@latest
```

From a checkout:

```sh
git clone https://github.com/tanguc/ay.git && cd ay
go build -o ~/.local/bin/ay ./cmd/ay
```

A plain `go build` shows a version taken from git; to stamp your own, add `-ldflags "-X main.version=0.1.0 -X main.commit=$(git rev-parse --short HEAD)"`.

macOS does not put `~/.local/bin` on `PATH` by default. For zsh:

```sh
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc
```

Open a new terminal and run `ay version`. Then write [the config](configuration.md#example), sign in with `ay login`, and check the setup with `ay doctor`.

To update, repeat the same steps. The binary is replaced in place; the config and credentials are not touched.

## Files

| Where | What | Written by |
|---|---|---|
| `~/.local/bin/ay` (or `$GOBIN/ay`) | the binary | you, at install |
| `~/.config/ay/config.yaml` | the config | the installer or you; `ay login` adds `accounts.<account>` entries and `<provider>-<name>` profiles, `ay logout` removes the profiles; `ay statusline` changes only the `statusline` block; agents can change that block, the models of an account and the default through [`ay mcp`](mcp.md) |
| `~/.config/ay/<gateway>.management-key` | the gateway management key | the installer, or you; `ay` only reads it |
| gateway config, through its management API | one client key and one `account-scope` pin per account, `account-scope` enabled and required | `ay login`; `ay logout` removes them |
| `~/Library/Caches/ay/claude-version.json` | the version of the last `claude` seen, so a launch doesn't run `claude --version` each time | every launch after `claude` changed; safe to delete |
| `~/Library/Caches/ay/errors.jsonl` | the last failures of `ay`, without private data, for `ay logs` | `ay`, when it ends with an error; safe to delete |
| `~/Library/Caches/ay/install.sh` | the installer | `ay upgrade`; safe to delete |
| `~/Library/Caches/ay/newest.json` | the newest versions, and when `ay` last looked | `ay doctor` and `ay logs`, once a day at most; safe to delete |
| `~/Library/Caches/ay/install-auto.sh`, `update.stamp`, `update.lock` | the installer of the last automatic update, when `ay` last looked for one, and a lock | [automatic updates](commands.md#automatic-updates); safe to delete |
| `~/.config/ay/update-state.json`, `update-said.json` | the last check and result, and what a start has told you | automatic updates; safe to delete |
| `~/.config/ay/no-auto-upgrade` | an empty file that turns automatic updates off | `ay upgrade --auto off` |
| `~/.config/ay/report-state.json` | when the last error report was sent, and hashes of the errors in it | `ay`, when it sends one; safe to delete |
| `~/.config/ay/no-telemetry` | an empty file that turns error reports off | you, or the installer with `--no-telemetry` |
| `~/.local/bin/ay-*` (next to the binary, or `links_dir`) | one symlink to `ay` per profile | `ay links`, `ay login` and each look for keys; `ay logout` and `ay links --remove` remove them |
| `~/.zshrc` / `~/.bashrc` | the `PATH` line, and the optional `eval "$(ay shell-init ...)"` line | you, at install; `ay` never edits rc files |
| `~/.config/ay/<gateway>.client-keys` | only for a gateway with `remote: true`: the client keys used here, mode 0600 | a start, `ay login` |
| `families.yaml` next to `config.yaml` | the models each account lists and what `ay` chose for its [family commands](accounts.md#a-command-per-model-family), no key | `ay login`, `ay models`, `ay sync`, and a look once a day; a change by hand is lost |
| `~/Library/Caches/ay/families.stamp` | when `ay` last looked for new models by itself | the look once a day; safe to delete |
| `~/.config/ay/synced.yaml` | the profiles of the keys a [gateway gives this computer](commands.md#connecting-a-computer), with hashes and no key | each look for changes; a change by hand is lost |
| `~/.config/ay/<gateway>.device-token`, `<gateway>.synced-keys` | the token of this computer and those keys, mode 0600, used only for the address they came from | `ay connect`, and each look; `ay disconnect` removes them |
| `~/.config/ay/sync-state.json`, `sync-said.json`, `sync.lock`, `~/Library/Caches/ay/sync.stamp`, `sync.slow` | the last look, which commands it made, what a start has told you, and a lock. `.ay-sync-*.tmp` next to them is a copy in the making; the next look deletes one that a crash left | each look |
| `~/Library/LaunchAgents/com.tanguc.ay-sync.plist`, or `ay-sync.service` and `ay-sync.timer` in `~/.config/systemd/user` | the background looks, without any key | `ay sync --background on`; `ay sync --background off` and `ay uninstall` remove them |
| each gateway `auth_dirs` credential | `model_aliases`, `priority`, `weight` keys | `ay login` and `ay fix-aliases` |
| `.ay-*.tmp` next to a credential | temporary copy, renamed over the credential or deleted within the same run | `ay fix-aliases`; only a crash can leave one |

`ay` creates no other files, and leaves nothing running unless you turn on `ay sync --background`: the processes that send error reports, install updates and look for keys end by themselves. Released versions send [error reports](commands.md#error-reports), look for [new versions](commands.md#updating) on GitHub once an hour at most, and download the installer for `ay upgrade` and automatic updates. All other network calls go to the configured gateway URLs: the `GET /v1/models` that `ay doctor` sends (a launch too, but only while no credential is in the auth dirs), the management API calls of `ay login`, `ay logout` and `ay doctor`, and the looks for keys on a gateway this computer is connected to.

`ay` needs no `sudo` for anything. Credential files are rewritten with mode 0600.

## Remove it by hand

```sh
ay logout <account>            # for each account: removes its key and pin from the gateway
ay sync --background off
ay links --remove
rm ~/.local/bin/ay
rm -r ~/.config/ay
rm -rf ~/Library/Caches/ay
```

Run `ay logout` first, while `ay` is still installed. When the last pin goes, it also turns `account-scope` off. If you added the `ay shell-init` line or the `PATH` line to your rc file, delete it and open a new terminal.

If you installed with the one-command installer, use [its uninstall](../README.md#uninstall) instead of deleting files, so its records stay right.

### Credentials

The files themselves belong to the gateway, and deleting them logs the account out, so leave them unless that is what you want. To take out only what `ay` added, for each credential it touched:

```sh
for f in ~/.ay-gateway/claude-*.json; do
  jq 'del(.priority, .weight, .model_aliases, ."model-aliases")' "$f" > "$f.tmp" \
    && chmod 600 "$f.tmp" && mv "$f.tmp" "$f"
done
```

Adjust the directory and file prefix to your `auth_dirs` (`copilot-*.json` for Copilot accounts). `jq` is part of macOS 15 and later. `ay` replaced any `priority` or `weight` that was already on the file, and that earlier value is not recoverable from `ay`; set it again by hand if you had one. The gateway may need a restart to drop the aliases.

## Build and test

```sh
go vet ./...
go test -race ./...
```

The tests run against temp directories and loopback `httptest` servers (one fakes the gateway's management API), with the exec step stubbed: no real `claude`, no real gateway, no network beyond loopback, and they never read your `~/.config`. They take about 20 seconds.

Layout: `cmd/ay` (commands), `internal/config`, `internal/launch`, `internal/accounts`, `internal/gateway`, `internal/pins`, `internal/testmgmt` (the fake management API), `testdata/` (an example config using every key). [DESIGN.md](../DESIGN.md) is the contract.
