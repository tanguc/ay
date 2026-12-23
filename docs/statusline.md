# Status line

In a session `ay` starts, the line at the bottom of Claude Code shows the account, the model and how full the context is:

```
Codex work | GPT-6 Luna | 20% context
```

The account comes from the profile `ay` started. A profile whose key can reach more than one account shows only the provider. The context percentage is of the window that profile has, for example 250K for a Codex account.

- [You already have a status line](#you-already-have-a-status-line)
- [Settings](#settings)
- [Our part in another status line](#our-part-in-another-status-line)
- [Changing it from Claude or another agent](#changing-it-from-claude-or-another-agent)

## You already have a status line

When Claude Code has a status line of yours, `ay login` or the first `ay` start on a terminal asks once whether to use AyStack's in ay sessions. Yes takes over the items and the separator of ccstatusline where `ay` has the same ones, and names the others; for other tools you get the default line. Without a terminal, or with `-p`, it does not ask and your line stays.

`ay` passes its line with `--settings` for that one session. It never writes a Claude Code settings file or the config of your status line tool, and plain `claude` keeps your line.

| Command | Does |
|---|---|
| `ay statusline replace` | AyStack's line in ay sessions |
| `ay statusline keep-mine` | back to your own |
| `ay statusline off`, `on` | no line from `ay`, or again |
| `ay statusline import` | take over the items of ccstatusline later |

Yours always wins when:

- your organization sets a status line in Claude Code's managed settings
- you start `ay` with a `--settings` file, or with `--settings` JSON that has a `statusLine`
- `ay` cannot read one of your settings files

## Settings

They are in `~/.config/ay/config.yaml`, all optional. A running session uses a change at the next refresh of the line.

```yaml
statusline:
  enabled: true
  items: [account, model, context]
  separator: " | "
  replace: true    # the answer to the question above
```

| Item | Shows |
|---|---|
| `account` | provider and account |
| `model` | the model in use, also after `/model` |
| `context` | how much of the context window is used |
| `directory` | the name of the current folder |
| `branch` | the git branch, or the commit when there is none |
| `effort` | the effort level |
| `cost` | Claude Code's estimate of what the session would cost at API prices, not what a subscription is billed |

An item with nothing to show is left out. On a narrow terminal the last items go first. `NO_COLOR` turns colours off.

```sh
ay statusline set items=account,model,branch separator=" - "
ay statusline preview items=account,cost    # show it, save nothing
ay statusline show                          # the settings, and whose line ay sessions get
```

## Our part in another status line

`ay statusline --segment` prints only the account, for example `Codex work`, and nothing outside an ay session. It needs no input and no network.

**ccstatusline:** add a Custom Command item with the command `ay statusline --segment`. If your line then says the account twice, remove ccstatusline's own account item.

**A script of your own:**

```sh
#!/bin/sh
input=$(cat)
model=$(printf '%s' "$input" | jq -r '.model.display_name')
account=$(ay statusline --segment)
echo "${account:+$account | }$model"
```

## Changing it from Claude or another agent

Sessions `ay` starts have a small MCP server, `ay mcp`, next to your own servers. You can ask Claude "show the git branch in my status line" and it changes these settings. It opens no port and needs no key.

| Tool | Does |
|---|---|
| `statusline_get` | the settings, the items there are and a preview |
| `statusline_set` | change `enabled`, `items`, `separator` or `replace` |
| `statusline_preview` | show a line without saving it |
| `status` | the profile, provider and account name of the session, and whether the gateway answers |

It can write only the `statusline` block. It cannot read or change accounts, keys, models, permissions or anything else, and its answers hold no email address or key.

`mcp: false` in the config turns it off. With `--strict-mcp-config` or `-p`, `ay` does not add it.

To use it from plain Claude Code or Codex:

```sh
claude mcp add ay -- ay mcp
codex mcp add ay -- ay mcp
```
