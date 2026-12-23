# Accounts and pins

What `ay login` and `ay logout` do, step by step. A pin is a client key that reaches only one account's credential; [ay-bulkhead](https://github.com/tanguc/ay-bulkhead) enforces it on the gateway.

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
4. Writes profile `claude-<account>` into your config, so `ay-<account>` runs Claude Code with the pin key. When the config has no `default:` and no other `claude-<account>` profile yet, the new profile becomes the default. When there is no `default:` and exactly one other `claude-<account>` profile (what plain `ay` was running), that one is written as the default, so it stays what plain `ay` runs. Your config's comments are kept. If that profile already exists for the account, only its `key_sha256` is set.
5. Links the `ay-<account>` command (see [Profile commands](commands.md#profile-commands)).

It ends with a short summary: the account, the email and the command to run, `run: ay-work` for an account named work (`run: ay work` when the command could not be made, with the reason above it). When the account is the default it adds that plain `ay` runs it too.

`ay login <name>` does the same for a name of your choice: an account already in the config logs in again as before, a new one skips the name question (and still asks the provider unless `--provider` is given). For scripts and installers, `ay login --provider claude [--name N] [--yes]` asks nothing: without a terminal the proposed name is taken, and on a terminal `--yes` takes it. Without a terminal and without `--provider`, `ay login` stops with exit 2 before any login. `--gateway` picks the gateway when the config has several (default: `main`), and `--no-browser` makes the gateway print the URL instead of opening it.

Codex, Copilot and Antigravity accounts get the account entry (Copilot accounts without an email: ay tells them apart by host) and, for Copilot, the `aliases` you list under the account (run `ay fix-aliases <account>` after adding them). They get no pin and no profile: account-scope pins and `claude-<account>` profiles are for Claude accounts.

An account can list `extra_credentials:`, credential ids or globs that ay-bulkhead matches (a Console API key entry such as `claude:apikey:<hash>`, for example). `ay login` puts them in the pin before the account's login file, so the pin key reaches them too. The pin order does not decide which credential serves a request: the gateway picks by `priority` among the credentials the pin lets through, so give the entry you want tried first the higher priority in the gateway config. After changing the list, run `ay login <account>` again; `ay doctor` fails a pin that misses one.

When the extra credentials sit in an ay-bulkhead scope of their own (Console keys no unpinned key may reach), add `shared: true` to the account. `ay login` then puts the pin in that scope and lists the account's login file under the pin's `shared` instead of `credentials`, so the pin key reaches the extra credentials and the login, while the login stays in the default scope for unpinned keys. `ay login` stops if no scope, or more than one, holds all the extra credentials. `ay doctor` checks that the pin shares the login.

Running `ay login` again reuses the key and changes nothing when everything is in place. The unpinned first key (`access.api-keys[0]`) is never touched and keeps reaching every account, as the bare `claude` profile expects.

Every Claude account gets a pin, the first one too. Otherwise the first account's profile would start reaching the second account as soon as it is added. The one exception: if the account is the only Claude account on its gateway and the gateway has no management key or no ay-bulkhead, `ay login` skips the pin, says so, and writes the profile on the gateway key. From the second account on, both are required.

If ay-bulkhead does not come up with the new config (an ay-bulkhead release that predates pins-only configs), `ay login` puts the gateway config back the way it was and tells you to upgrade ay-bulkhead.

`ay logout <account>` undoes steps 2 to 4: it removes the key, then the pin, then the profile and the aliases. When no pin and no scope is left, it takes `account-scope` out of `plugins.require` and disables it, so the gateway does not refuse to start. It leaves the credential and the `accounts.<account>` entry; delete the credential file to sign the account out of the gateway. A `claude-<account>` profile with keys of your own (a label, for example) is kept, without its `key_sha256`.

For a gateway with no local `config:` file (a remote gateway on `key_env`), the profile also gets `key_env: AY_KEY_<ACCOUNT>`: export the gateway's `access.api-keys` entry whose SHA-256 starts with the prefix `ay login` prints.
