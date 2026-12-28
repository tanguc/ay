# Troubleshooting

`ay doctor` checks the config, `claude`, the gateway, credentials and pins, and is the first thing to run. To ask somebody for help, run `ay logs --copy` and paste the result: it holds your versions, what `ay doctor` finds and the recent errors, without your prompts, keys, emails or account names. Released versions also send new errors on their own; [Error reports](commands.md#error-reports) says what is in them and how to turn that off.

| You see | Cause and fix |
|---|---|
| `API Error: 400 unknown provider for model ...` in Claude Code | The gateway does not offer that model for the account. Run `ay doctor`; for a Claude account, `ay fix-aliases` repairs it. |
| `ay version` still shows the old version after an upgrade | A second `ay` comes first on `PATH`. `ay doctor` names both files (`FAIL two ay on this Mac`); an old `ay` cannot, so run `which -a ay`. Remove the one that is not in `~/.local/bin`, then open a new terminal. |
| `this ay was built from a checkout, so ay upgrade leaves it alone` | Update the checkout and build it again. |
| `the AyStack installer did not install this ay` | You put this file there by hand. Remove it, then run the install command the message shows. |
| `this is ..., but the ay the installer keeps up to date is ...` | You have two. Remove the first one, or run the upgrade with the full path the message shows. |
| `ay upgrade: cannot reach ...` | No internet connection, or a company proxy. Set `HTTPS_PROXY` to the address of the proxy; it has to let `github.com` and `release-assets.githubusercontent.com` through. |
| `... answered with a web page instead of the installer` | A company proxy wants you to sign in. Open any page in your browser, sign in there, and run `ay upgrade` again. |
| `the installer does not match the checksum of its release` | The file was changed or damaged on the way. Nothing was run. Try again, on another network if it stays. |
| `ay: command not found` | `~/.local/bin` is not on `PATH`. Add the `PATH` line from [docs/install.md](install.md#install-by-hand) and open a new terminal. |
| `ay: read config: open .../config.yaml: no such file or directory` (exit 2) | No config yet. Write `~/.config/ay/config.yaml`, or set `AY_CONFIG`. `ay` never creates one. |
| `ay: config: yaml: unmarshal errors: ... field X not found` (exit 2) | Unknown or misspelled key. Unknown keys are rejected. |
| `ay: unknown profile or command "x"` (exit 2) | Not a command, and no profile or account is called `x`. `ay list` shows the names. |
| `ay: no account is signed in; run: ay login` (exit 1) | The gateway has no credential and serves no model yet. Run `ay login`. |
| `ay: no default profile; ...` (exit 2) | Plain `ay` with no `default:` and not exactly one `claude-<account>` profile. Run `ay default <name>`. |
| `ay: claude not found on PATH; install Claude Code with: ...` (exit 1) | Run the command it prints, then open a new terminal. If `claude` is already in `~/.local/bin`, the message says to add that directory to `PATH` instead. |
| `ay: Claude Code 2.1.300 is too old, ay needs 2.1.354 or later` (exit 1) | Run `claude update`. A Homebrew install isn't updated by that command: use `brew upgrade claude-code`. If the newest version you can get is still older, set `min_claude_version` in the config. |
| `warning: cannot tell the Claude Code version` | `claude --version` failed or printed no `X.Y.Z`. `ay` starts it anyway. |
| `ay: gateway main: read gateway config: open ...` (exit 1) | The gateway's `config:` path in your config does not exist. |
| `ay: gateway main: empty client key (... access.api-keys)` (exit 1) | The gateway config has no client key under `access.api-keys`. Add one, or use `key_env`. |
| `FAIL gateway main ...: connection refused` in `ay doctor` | The gateway is not running at that `url`. Start it; `ay` does not. |
| `warning: work account login unavailable (no credential), using the gateway key` | No credential for that account yet. Run `ay login claude-work`. The run continues on the gateway key without claude.ai features. |
| `work: no credential found` from `ay fix-aliases`, or `FAIL account work` | No `claude-*.json` with that `email` in the gateway's `auth_dirs`. Check `email:` and `auth_dirs:`, then `ay login claude-work`. |
| `warning: work account login unavailable (no answer in time), using the gateway key` | A remote gateway took more than 3 seconds. The session works without the claude.ai features; start it again to get them. |
| `gateway main is remote and did not give its client keys: ...` (exit 1) | The first start of this profile here needs the gateway's management API. Check the tunnel and `management_key_file:`, then run `ay doctor`. |
| `field remote not found in type config.Gateway` | This `ay` is older than the setting. Run `ay upgrade`. |
| `ay: gateway login: fork/exec ...: no such file or directory` | The gateway's `binary:` path is wrong. |
| `ay: ay login asks for the provider on a terminal; without one, pass --provider ...` (exit 2) | `ay login` ran from a script or a pipe. Add `--provider claude` (or `codex`, `copilot`). |
| `This is already ay-claude-acme; its sign-in was renewed.` | You asked for a new account, but that sign-in is one you already have. Nothing else changed. To add another, sign out in the browser or pick the other organization there, and run `ay login` again. |
| `... signed in to another organization than account acme, which stays as it was` | Your email has several organizations. Pick the right one in the browser, or add this one with `ay login --provider claude`. |
| `no command for its GPT models: there is a profile ... already` | A family command would have had the name of something that is there. Give it another one with the command it prints, `ay models copilot-work-gpt --name <name>`, or leave it: your profile keeps the name. |
| `no models for copilot-work-gpt: families.yaml is damaged` | `ay` cannot read what it knows about the [family commands](accounts.md#a-command-per-model-family). `ay models copilot-work --families on` writes the file again, with your changes. Until then `ay-copilot-work` works, and plain `ay` starts it if a family command was your default. |
| `The requested model is not supported` in a session on Copilot | Copilot lists models that it refuses for some plans. Choose another with `/model`. The [family commands](accounts.md#models-that-copilot-refuses) leave it out after the next `ay sync`. |
| `--host is only for --provider copilot`, `only addresses like acme.ghe.com work` (exit 2) | Give `--host` with Copilot only, as `github.com` or your company's address ending in `.ghe.com`. |
| `ay: the new claude credential belongs to an account at @domain ...` | The browser was signed in to a different account. Move that credential file out of the auth dir, sign in to the right one, rerun `ay login`. |
| `ay: gateway main: no management key (set management_key_file ...)` | A second account of the same provider needs a pin, and the gateway has no management key `ay` can read. Write it to a 0600 file and set `management_key_file:` (see [Management key file](configuration.md#management-key-file)). |
| `management key file ... is mode 0644, want 0600` | `chmod 600` the file. |
| `management API refused the key (401 Unauthorized)` | The key in the file is not the gateway's `management.secret-key`. Five wrong tries ban the address for 30 minutes. |
| `ay-bulkhead (plugin account-scope) is not installed on this gateway` | A second account of the same provider needs ay-bulkhead. Install it (ay-shipyard `--components bulkhead`), then rerun `ay login`. |
| `account-scope did not become active with the pin, the change was rolled back` | Usually an ay-bulkhead release that predates pins-only configs. Upgrade it, restart the gateway, rerun `ay login`. `grep account-scope` in the gateway log has the reason. |
| `scope acme of gateway main lists the key of account acme but no pattern of it matches the login` | The login would be open to other keys. Add the pattern from the message to the scope in the gateway config, then rerun `ay login`. See [Accounts bound by a scope](accounts.md#accounts-bound-by-a-scope). |
| `one key cannot reach accounts of these account-scope scopes together` | ay-bulkhead allows one scope besides the default one per key. Make one key per scope (see [Pins for several accounts](accounts.md#pins-for-several-accounts)). |
| `a client key that is not this account's has that name` | `ay key add` made a key with the name of the account you are adding. Run `ay key remove <name>`, then `ay login` again; `ay key add` can make the key again under another name. |
| `account-scope is not active on gateway main, so nothing limits these keys to their accounts` | ay-bulkhead is off, missing or refused its config, so every key can reach every account. `ay doctor` and `grep account-scope` in the gateway log say why. |
| `profile claude-work exists and is not for account work` | You have a profile by that name for something else. Rename it, then rerun `ay login`. |
| `ay: several accounts are called work, use one of: ...` (exit 2) | A Claude and a ChatGPT account, for example, share the name. Use one of the full names it lists. |
| `no profile written, ay found no models for this account` | The gateway lists no model for it that `ay` knows, or has not asked the provider yet. Run `ay login <account>` again, or write the profile it prints. |
| `signing in to Gemini needs your own Google OAuth client` (exit 2) | Set the variables it names (see [Gemini](accounts.md#gemini)). |
| `gateway main does not know this computer any more` | Somebody took it away in the back office, or it was not used for 90 days. Run `ay connect main`. The commands work as long as their keys do. |
| `gateway main cannot tell by itself whose computer this is` | It does not have exactly one owner. Run `ay connect main` and say yes in the back office. |
| `nobody said yes in time` | The code works for 10 minutes. Run `ay connect` again. |
| `gateway main gave no answer when ay connected this computer` | `ay` does not try again by itself, because each try can add a computer there. In the back office, under your name and Computers, take away the one that was never used, then run `ay sync`. |
| `config.yaml is a link to ..., and nothing is there` | The disk it is on is not connected. `ay` starts nothing and changes nothing until it is there. |
| `gateway main is not in config.yaml any more, but its keys are still on this computer` | Run `ay disconnect main`, or put the gateway back into the config. |
| `gateway main has as many computers of yours as it allows` | A person can connect 10. Take one away in the back office of the gateway, under your name and Computers, then run `ay sync`. |
| `no command for claude-x from gateway main` | The rest of the line says why. A key without an account, or one that is paused, gets its command by itself once it works. |
| `gateway main does not hand out keys to computers` | It is too old, or its back office is off. `ay` asks again after a day, `ay sync` right away. |
| `no ay-claude-gmail command: ...` from `ay sync` | Something else has that name. Rename it and run `ay sync`, or use `ay run claude-gmail`. |
| `the default profile claude-gmail is gone` | The gateway took its key back. Choose another one with `ay default <name>`. |
| `claude-gmail comes from gateway main, and ay keeps it as it is there` | Its models and its sign-out are not decided here. See [Connecting a computer](commands.md#connecting-a-computer) for models of your own. |
| `the client key of profile claude-work is paused` or `expired on ...` | The gateway refuses the key because of a rule. Run `ay key resume <name>`, or `ay key limits <name> --expires <date>`; `ay login` keeps the rule. |
| `the client key of profile claude-work was replaced by a new one ...` | The key was renewed on the gateway. Run `ay login claude-work` to change the profile to the new one. |
| `gateway main refuses its client key, which has rules` | The gateway went back to 0.6 or earlier, which does not know rules and refuses such keys. Update it, or run `ay login <account>` for a key without rules. |
| `every client key has rules, so there is none for profile ...` | Profiles without a key of their own use the first key of `access.api-keys`, and the gateway has none left there. Add one to the gateway config. |
| `the gateway still has the rules of an earlier key with that name` | Its pin is gone, the rules are not. Take another name for `ay key add`, or run `ay key remove <name>` first. |
| `this is the gateway's only client key` | Without a client key the gateway lets everyone in, and without its pin the key would reach every account, so nothing was changed. Make another key with `ay key add`, then run the command again. |
| `gateway main is too old: pausing, renewing and limiting client keys needs a gateway newer than 0.6` | Update the gateway with `ay upgrade`, on the machine it runs on. |
| `this is the gateway's first client key` | `ay` and other tools use the first entry of `access.api-keys` as the gateway's own key, so it can have no rules. Make another key with `ay key add`. |
| `profile claude-work: no client key with key_sha256 ...` | The pin key is gone from the gateway config. Rerun `ay login claude-work`. |
