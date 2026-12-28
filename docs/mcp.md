# Tools for agents

Sessions `ay` starts have a small MCP server, `ay mcp`, next to your own servers. You can ask Claude "which account is this", "use Opus 5.6 on my work account", "rename ay-copilot-work-gpt to ay-gpt" or "why does ay not work". It opens no port and needs no key.

| Tool | Does | Changes |
|---|---|---|
| `accounts_list` | your accounts with provider, models and command, the default, and the profile this session runs on (`unknown` when `ay` did not start it). Keys a [gateway gives this computer](commands.md#connecting-a-computer) are listed apart, under `from_gateway` | nothing |
| `status` | the profile, provider and account of the session, whether its key came from the gateway, and whether the gateway answers | nothing |
| `doctor` | the checks of `ay doctor` and the errors of the last 24 hours, cleaned as in [`ay logs`](commands.md#asking-for-help) but with your account names | nothing |
| `updates_check` | the versions `ay upgrade --check` shows, and whether [automatic updates](commands.md#automatic-updates) are on | nothing |
| `models_set` | change the models of an account, as `ay models` does; only models the account has | the models and window of its profile, and for Claude accounts the model aliases in its credential file |
| `families_list` | the [commands per model family](accounts.md#a-command-per-model-family): models, the command or why there is none, and what else the family has. Of one account, or of all | nothing |
| `family_set` | change one family: its models or its name, as `ay models <family command>` does | `families` of the account in the config, and the command |
| `command_rename` | give the command of a family another name. Other commands keep theirs | the same |
| `sync` | look for new models of the family commands and for keys from a gateway, as `ay sync` does | `families.yaml`, `synced.yaml` and their commands |
| `default_set` | choose what plain `ay` starts, as `ay default` does | `default` in the config, or in `synced.yaml` for a key from a gateway or a family command |
| `statusline_get`, `statusline_set`, `statusline_preview` | the [status line](statusline.md) | the `statusline` block |

New models take effect at the next start of that account; open sessions keep theirs. `models_set`, `family_set`, `command_rename` and `default_set` return the setting before and after, so a change is easy to take back.

The tools cannot sign in or out, install or upgrade anything, start, stop or configure the gateway, or change keys, permissions, automatic updates or error reports. Their answers hold no keys, no email addresses, no paths of credentials and no address of a company's GitHub or of a gateway on another machine.

## In other sessions

```sh
ay mcp install
```

This gives the tools to every Claude Code session, and to Codex if you have it, also when `ay` did not start them. It uses `claude mcp add --scope user` and `codex mcp add`, and says what it did. You can run it again at any time. A server of your own that is called `ay` stays as it is. `ay mcp uninstall` takes the tools out again.

A session `ay` starts has the tools once even so: Claude Code then uses the server `ay` passes to it instead of the installed one.

## Turning it off

`mcp: false` in the config turns all of it off: `ay` adds no server to its sessions, and an installed one offers no tools. With `--strict-mcp-config` or `-p`, `ay` does not add it either.
