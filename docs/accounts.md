# Accounts and pins

What `ay login` and `ay logout` do, step by step. A pin is a client key that reaches only one account's credential; [ay-bulkhead](https://github.com/tanguc/ay-bulkhead) enforces it on the gateway.

`ay login` with no argument asks which provider to sign in to (Claude, ChatGPT / Codex or GitHub Copilot; [Gemini](#gemini) when it is set up), runs the gateway login, which prints a link to open in the browser, and reads who signed in from the new credential. It then proposes an account name and waits for Enter or another name. The account's command is `ay-<provider>-<name>`:

| Provider | An account called work |
|---|---|
| Claude | `ay-claude-work` |
| ChatGPT / Codex | `ay-codex-work` |
| GitHub Copilot | `ay-copilot-work` |
| Gemini | `ay-gemini-work` |

The proposed name comes from the sign-in:

| Signed in as | Proposed name |
|---|---|
| a company address, `jane@acme.example` | the organization label of the domain: `acme` (also for `eu.acme.example` and `acme.co.uk`) |
| a webmail address (Gmail, Outlook, Hotmail, iCloud, Proton, Yahoo, GMX and a few others), `jane.doe@gmail.com` | the first word of the local part, `jane`; the whole local part when that word is a single letter (`j.doe` gives `j-doe`), `+tags` dropped |
| a GitHub user (Copilot), `Octo_Cat` | the user name, `octo-cat` |
| Copilot on a company GitHub, `acme.ghe.com` | the company, `acme` |

Names use lower-case letters, digits and dashes, 40 characters at most, and cannot be a provider's name. A name already used by an account of the same provider, or by a `<provider>-<name>` profile, gets `-2`, `-3` and so on. Two providers can each have an account called `work`. If you type the provider too (`codex-work` for a ChatGPT account), it is not repeated in the command.

In the config, a Claude account is listed under its name (`work`) and any other under `<provider>-<name>` (`codex-work`). A Claude account gets `claude-work` when `work` is already used there. Commands that take an account accept both forms. When several accounts have the short name, they list the full ones and exit 2.

The whole run is:

1. Runs the gateway login and reads the email from the new credential. For an account already in the config, the credential must belong to it. A new account is written into your config (`provider`, `gateway`, and `email`, or `user` for a GitHub user), keeping its comments.
2. For Claude, writes the `<model>-<account>` aliases on the credential, for clients that cannot send a key (iTerm, for example).
3. Takes the models you chose, or the proposal (see [Choosing models](#choosing-models)).
4. Makes a pin: a new random client key in the gateway's `access.api-keys`, and an ay-bulkhead pin named after the account that lets that key reach only the account's credential file. It enables `account-scope` and adds it to `plugins.require` if needed. All of that goes to the gateway in one management API call, guarded by the config's ETag, so a running gateway picks it up without a restart.
5. Writes profile `<provider>-<name>` into your config, which runs Claude Code with the pin key. The first account's profile becomes the default. When there is no `default:` but plain `ay` was running the only Claude account profile, that one is written as the default, so it stays what plain `ay` runs. If the profile already exists for the account, only its `key_sha256` is set. A profile of that name you wrote for something else is left alone.
6. For an account with models of several makers, chooses the models of each family (see [A command per model family](#a-command-per-model-family)).
7. Links the commands (see [Profile commands](commands.md#profile-commands)); with an account of its provider there, plain `ay-claude`, `ay-codex` or `ay-copilot` goes away. An `ay-<name>` command an older version made for a Claude account is replaced by `ay-claude-<name>`.

It ends with a short summary: the account, who signed in and the command to run, `run: ay-codex-work` (`run: ay codex-work` when the command could not be made, with the reason above it). When the account is the default it adds that plain `ay` runs it too.

`ay login <name>` does the same for a name of your choice: an account already in the config logs in again as before, a new one skips the name question. `ay login codex-work` names the provider as well, `ay login codex` only the provider, and `ay login work` asks for it when no account is called work. For scripts and installers, `ay login --provider claude [--name N] [--yes]` asks nothing: without a terminal the proposed name is taken, and on a terminal `--yes` takes it. Without a terminal and without `--provider`, `ay login` stops with exit 2 before any login. `--gateway` picks the gateway when the config has several (default: `main`), and `--no-browser` makes the gateway print the URL instead of opening it.

## GitHub Copilot on a company GitHub

Companies with GitHub Enterprise Cloud and data residency have their own address, such as `acme.ghe.com`. `ay login` asks for it after you choose Copilot, or takes it from `ay login --provider copilot --host acme.ghe.com`. You can paste any page of it: `ay` keeps the host and drops the rest. A GitHub Enterprise Server on a domain of its own does not work with Copilot sign-in. The page to open and the code are the company's, and its own sign-in page may come first.

`ay` tells two Copilot accounts apart by host and user, so github.com and a company account stay separate, each with its key. The host is saved as `host:` on the account, and `ay login copilot-acme` uses it without asking.

## Signing in on a remote gateway

With `remote: true` on the gateway (see [A gateway on another machine](configuration.md#a-gateway-on-another-machine)), `ay login` asks and shows the same. The provider sends the browser to a port of this machine: 54545 for Claude, 1455 for ChatGPT, 51121 for Gemini. `ay` listens there during the sign-in, so do not forward these ports to the gateway's machine. When one is taken, or the browser is elsewhere, paste the address the browser ended on.

Copilot on github.com works the same with its code. For a [company GitHub](#github-copilot-on-a-company-github) the management API has no sign-in: run `ay-gateway -config <its config> -copilot-login -copilot-host acme.ghe.com` on the gateway's machine, then `ay login --provider copilot --host acme.ghe.com` here, which takes the sign-in it finds there. Gemini needs its Google OAuth client in the environment of the gateway, not of `ay`.

## Signing in again

Signing in with an account you already have renews it: `ay` says `This is already ay-claude-work; its sign-in was renewed.`, whatever `--name` you gave, and keeps the key, the profile and your edits to it. An interrupted `ay login` can be repeated the same way.

An account is one email in one organization. The same Claude or ChatGPT email in another organization or workspace is another account, with a name of its own (`acme-2` is proposed). `ay` records which one as `org:`, a short hash. For an account written by an older version it reads that from the credential the account is pinned to, at your next `ay login`.

When your ChatGPT plan changes, the new sign-in gets a new file. `ay login` moves the account to it, and deletes the older file of the same workspace and email once the gateway lists models for the new one. If it cannot check that, it keeps the file and says where it is.

## Choosing models

Claude Code has fixed model slots, which you switch between with `/model`. `ay` calls them Hardest (fable), Strong (opus), Everyday (sonnet) and Fast (haiku); config files and flags use the name in brackets. Hardest is optional. Claude Code starts on one of them, and also uses Fast for small background jobs. After the account name, `ay login` shows which of the account's models would fill them. Enter accepts everything; Up, Down and Enter on a row open the list of models this account has. The Hardest row is there only when it has a model, or when the account has one that no other row uses.

```
Which models should ay-copilot-acme use?
  Hardest (fable)    none        optional
  Strong (opus)      Opus 5.6    hard problems
  Everyday (sonnet)  Sonnet 5.6  most work
  Fast (haiku)       Haiku 5.5   background work, shorter conversations

  Starts on          Sonnet 5.6  everyday

> Use these
```

`ay models acme` shows the same screen later, or takes flags (see [Changing models](commands.md#changing-models)). Without a terminal, or with `--yes`, `ay login` takes the proposal. The proposal is the newest version of each family `ay` knows (Opus, Sonnet and Haiku, or Sol, Terra and Luna), so a new release needs no new `ay`. For an account with none of those it is the newest chat model. Image, audio, video, embedding and review models are never offered. With only one or two models the slots share them.

The choice is in the profile, where you can also change it by hand:

```yaml
profiles:
  codex-work:
    account: codex-work
    models:
      opus: gpt-6-luna
      sonnet: gpt-6-luna
      haiku: gpt-5.6-luna
      main: gpt-6-luna
    window: 250000
    autocompact_pct: 90
    key_sha256: ...
```

A later `ay login` keeps your choice. When the account no longer has one of the models, it says which and shows the screen again; without a terminal it only says so.

`window` is the longest conversation before Claude Code compacts it. `ay` makes it fit the models in Hardest, Strong and Everyday and the one it starts on: 250000 on ChatGPT, 190000 on Copilot, 950000 on Gemini, or less when the gateway reports a lower limit. Haiku on Copilot takes 95000 only. That counts when Claude Code starts on it, not when it only does the background jobs, so before you switch to it with `/model` in a long session, run `/compact`. `ay models` keeps a smaller window you set yourself.

### Claude accounts

A slot set to "Default" follows `claude_models`, the list all Claude accounts share, and moves to a new version when that list does. Any other choice is for this account only and stays on its version until you change it. The credential gets a `<model>-<account>` alias for it as well.

### Where the list comes from

`ay` asks the gateway, which uses no quota. What that says depends on the provider:

| Account | The list is |
|---|---|
| GitHub Copilot | what GitHub offers this account, with your company's policy applied |
| ChatGPT / Codex | the gateway's list for the plan named in the sign-in (free, Go, Plus, Pro, Team, Business). For any other plan it is the Pro list, which can hold models you do not have |
| Claude | the gateway's general list. Claude does not say which models a plan includes, and `ay` does not claim to know |

If the gateway lists no chat model within 30 seconds, the account is still added, and `ay login` prints the profile to write. After writing it, run `ay login codex-work` again to give it its key.

Copilot models have IDs that start with `copilot/`, and no aliases are needed for them. `aliases:` under a Copilot account adds more names; run `ay fix-aliases <account>` after changing them.

A Copilot entry without `user:`, from an older version, stands for any user on its host; add `user:` before you sign in a second one.

## A command per model family

Some accounts sell models of several makers: Copilot has Claude, GPT and Gemini. `ay login` sorts such an account's models by family with its [model catalog](commands.md#the-model-catalog) and makes a command for each:

```
A command per family of its models:
  ay-copilot-work-claude  Opus 5.6, Sonnet 5.6, Haiku 5.5
  ay-copilot-work-gemini  Gemini 4 Carbon, Gemini 4 Neon, Gemini 4 Hydrogen
  ay-copilot-work-gpt     GPT-6.2 Astra, GPT-6.2 Sol, GPT-6.1 Terra, GPT-6 Luna
```

In such a session `/model` shows the models of that family. `ay-copilot-work` stays as it is, and all of them use the key of the account.

A family gets a command by itself when it has three models or more, one each for Strong, Everyday and Fast, and when at least one other family has that too. An account of one maker, such as Claude or ChatGPT, has only its own command. An account you had before gets the commands when you sign in to it again with `ay login copilot-work`. An update of `ay` alone makes none, and `ay logout` removes them with the account. For a family with fewer models, such as Grok or Kimi, write [one of your own](#families-of-your-own).

Hardest is never empty here: Claude Code would show a Fable row there that the provider refuses. Without a model of its own it repeats Strong.

### Changing a family

`ay models copilot-work` lists the commands of the account and changes the one you choose: its models or its name. With flags:

```sh
ay models copilot-work-gpt --opus copilot/gpt-6-sol     # another model for Strong
ay models copilot-work-gpt --opus default               # back to what ay chooses
ay models copilot-work-gpt --extra copilot/gpt-5.3-codex   # one more row in /model
ay models copilot-work-gpt --name gpt                   # the command is ay-gpt now
```

A slot you did not change moves to new versions: `ay` looks at the account's list once a day while you use it, and right away with `ay sync`. What you changed stays, whatever a sign-in, a look or an update brings. A family whose models all leave the account's list has no command until they are back.

Models that have no row in `/model` still work. `ay models copilot-work-gpt` lists them, and `ay-copilot-work-gpt --model copilot/gpt-6-sol` starts one.

A name that is in use is never taken: a profile, an account or a program called like that stays, and `ay` says which family has no command and how to give it another name. To have a family set up your own way, write a profile with its name in `config.yaml`.

Your changes are in `config.yaml`, under the account:

```yaml
accounts:
  copilot-work:
    provider: copilot
    gateway: main
    user: octo-cat
    families:
      gpt:
        name: gpt          # ay-gpt
        models:
          opus: copilot/gpt-6-sol
          main: opus       # the slot it starts on
          extra: copilot/gpt-5.3-codex
      claude:
        name: opus
```

What `ay` chose is in `families.yaml` next to it. A family command takes everything else from the profile of the account: the key, `label`, `env`, `claude_args` and the rest.

### Families of your own

```yaml
families:
  - name: grok
    match: ["grok-*"]
  - name: small
    match: ["*-haiku-*", "*-luna", "*-flash*"]
```

`match` takes model IDs in any case, without what is before the last `/`; `*` stands for any text. These families are checked before those of the catalog, in this order, and a model is in the first one that matches. With the name of a family of the catalog, yours takes its place. Each account with such a model gets a command for it (`ay-copilot-work-small`), however few models it has: at the next sign-in, or with `ay sync` when the account has family commands already. Take it out of the config, and the command goes with the next `ay sync` or daily look.

### Models that Copilot refuses

Copilot lists models that it then refuses for some plans, and the gateway's list does not say which. `ay` never asks a model to find out, because each question counts against your plan. Its own choice leaves out Fable and Gemini Argon, which Copilot listed and refused on the business plan we tried. When somebody used a model and Copilot turned it down, the gateway remembers that for some hours; `ay` takes the model out at its next look and keeps it out until you sign in again. You can always choose it yourself.

## Gemini

The gateway signs in to Gemini through Google Antigravity with your own Google OAuth client, and none is included. Set `AY_ANTIGRAVITY_CLIENT_ID` and `AY_ANTIGRAVITY_CLIENT_SECRET` in the shell where you run `ay login`, and in the environment of the gateway service, which needs them to renew the sign-in. `ay login` then offers Gemini, and an account called work is `ay-gemini-work`. Without them it stops before opening the browser and says which one is missing.

## Extra credentials

A Claude account can list `extra_credentials:`, credential ids or globs that ay-bulkhead matches (a Console API key entry such as `claude:apikey:<hash>`, for example). `ay login` puts them in the pin before the account's login file, so the pin key reaches them too. The pin order does not decide which credential serves a request: the gateway picks by `priority` among the credentials the pin lets through, so give the entry you want tried first the higher priority in the gateway config. After changing the list, run `ay login <account>` again; `ay doctor` fails a pin that misses one.

When the extra credentials sit in an ay-bulkhead scope of their own (Console keys no unpinned key may reach), add `shared: true` to the account. `ay login` then puts the pin in that scope and lists the account's login file under the pin's `shared` instead of `credentials`, so the pin key reaches the extra credentials and the login, while the login stays in the default scope for unpinned keys. `ay login` stops if no scope, or more than one, holds all the extra credentials. `ay doctor` checks that the pin shares the login.

## Pins

Running `ay login` again reuses the key and changes nothing when everything is in place. The unpinned first key (`access.api-keys[0]`) is never touched and keeps reaching every account, as the bare `claude` profile expects.

A pin key can have [rules](commands.md#rules-for-a-key) on gateways after 0.6: a pause, an expiry date, allowed models or limits. `ay login` keeps them, also when it has to make a new key. `ay key renew <name>` changes the profile to the new key by itself; after a key was renewed another way, run `ay login <account>`. `ay logout` removes the rules with the key.

`ay logout` never leaves the key behind without its pin, since it would then reach every account. When it is the gateway's only client key, `ay logout` changes nothing and asks you to make another one first.

Every account gets a pin, the first one too. Otherwise the first account's profile would start reaching the second account as soon as it is added. The one exception: if the account is the only one of its provider on its gateway and the gateway has no management key or no ay-bulkhead, `ay login` skips the pin, says so, and writes the profile on the gateway key. From that provider's second account on, both are required. A Copilot account's models can only be read with the management key, so without it you write that profile yourself.

If ay-bulkhead does not come up with the new config (an ay-bulkhead release that predates pins-only configs), `ay login` puts the gateway config back the way it was and tells you to upgrade ay-bulkhead.

`ay logout <account>` undoes steps 2 to 7: it removes the key, then the pin, then the profile, its commands and the aliases. When no pin and no scope is left, it takes `account-scope` out of `plugins.require` and disables it, so the gateway does not refuse to start. It leaves the credential and the `accounts.<account>` entry; delete the credential file to sign the account out of the gateway. A profile with keys of your own (a label, for example) is kept, without its `key_sha256`; its family commands go all the same. What you changed about the families stays in `accounts.<account>` for the next sign-in.

For a gateway with no local `config:` file (a remote gateway on `key_env`), the profile also gets `key_env: AY_KEY_<ACCOUNT>`: export the client key in the gateway's `access` block whose SHA-256 starts with the prefix `ay login` prints.

## Accounts bound by a scope

You can also bind an account in the gateway config yourself, with an ay-bulkhead scope that lists the key of the account's profile (`key_sha256`) and a pattern for its login:

```yaml
plugins:
  configs:
    account-scope:
      scopes:
        acme:
          credentials: ["claude-*@acme.example.json"]
          client_keys_sha256: ["<sha256 of the key>"]
```

`ay login` then makes no pin and no key and says so, and `ay doctor` names the scope. The login has to stay inside the scope, since every other key would reach it outside. When the account has a login that no pattern matches, `ay login` stops before the sign-in. When only the new file shows it, `ay login` removes that file again. Both say what to add to the scope. It also stops when account-scope is not active, when the key is in a second scope or a pin as well, when two scopes match the login, and when it cannot ask the gateway.

`ay logout` removes only the login file. Other programs may use the same key, and they lose the account too, so it says that and asks first (`--yes` skips the question). The scope, its key and your profile stay, and `ay login` signs in again. No `ay` command removes or renews a client key that a scope lists.

An account whose login is in a scope, but whose profile has no key yet, gets no pin or key either: a pin of its own would not reach the login. Set `key_sha256` of its profile to a key of the scope.

## Going on with another account

`ay-claude-hybrid` runs on several Claude accounts. The first one answers until it is at its limit or refused, then the next one does. When the limit is over, new sessions use the first one again; a running session can stay where it is.

`ay login` asks about it once, on a terminal, when you add your second Claude account:

```
When Work is at its limit, go on with Home?
  Yes  with one more command, ay-claude-hybrid
> No   to do it later: ay hybrid work home
```

```sh
ay hybrid work home      # make it, or change the accounts and their order
ay hybrid                # which accounts it uses
ay hybrid --remove       # remove it; the accounts and their own commands stay
```

The other commands don't change: `ay-claude-work` still uses `work` and nothing else.

It has a client key of its own on the gateway, `claude-hybrid`, and a profile of that name in your config. Which accounts it uses, and in what order, is only on the gateway. When somebody changes the order there, `ay hybrid` shows that. The profile starts with the models of the first account, and you can edit it like one of your own. `ay logout` takes an account out of it, and removes it when only one is left.

This needs ay-gateway 0.13 or newer. The accounts have to be on the same gateway and answer to the usual model names, so not `fork: false`.

## Pins for several accounts

`ay key add <name> --accounts a,b` makes a pin called `<name>` that reaches several accounts. An account stands for what its own pin holds: its login file and its `extra_credentials`. A Console API key listed there is billed to whoever pays for it, and `ay key add` prints which ones come along.

ay-bulkhead puts a pin in one scope. It can take accounts of the default scope along through `shared`:

| The accounts are in | The pin |
|---|---|
| the default scope | `credentials` with all of them |
| one other scope | `scope` with that one, `credentials` with all of them |
| one other scope and the default scope | `scope` with the other one, its accounts in `credentials`, those of the default scope in `shared` |
| two other scopes | not possible, `ay key add` stops: make one key per scope |

`ay key add` also stops, and changes nothing, when it cannot be sure the key reaches only the accounts you named:

- two scopes claim the same credential
- a pattern in `extra_credentials` also matches the sign-in of another account
- the entry of an account has no `email`, `user` or `org` and several sign-ins fit it

The pin names the sign-in files the accounts have now. When an account moves to a new file, after a ChatGPT plan change for example, `ay login` updates the account's own pin but not these. The key then keeps the old sign-in and never gets another one; remove it and add it again.

`ay login` and `ay logout` leave a client key alone when a new account has the same name. `ay login` stops and tells you to free the name with `ay key remove`.
