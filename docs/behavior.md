# Selection and verification behavior

`ccenv` chooses a profile each time it launches Claude Code. It does not rely on a `cd` hook or a persistent shell variable. This lets one terminal run different projects concurrently without changing a shared active account.

## Selection order

| Priority | Source | Example |
| --- | --- | --- |
| 1 | `ccenv run --profile NAME -- ...` | One launch uses `NAME`, regardless of dotfiles. |
| 2 | Nearest `.ccenv` at or above the working directory | A selector in `/work/team` applies to `/work/team/project/src`. |
| 3 | `default` in the user config | Used only when there is no selector on the path. |

The directory search includes the current directory and walks to the filesystem root. A nearer file wins. A selector may contain blank lines and `#` comments, but exactly one non-comment profile name. Names start with an ASCII letter or digit and may then contain ASCII letters, digits, `.`, `_`, and `-`. The file cannot specify a directory path or shell command.

An empty, invalid, or unknown selector is an error. `ccenv` does not fall back to a parent selector or global default in that case. With no selector and no default, it also stops. This prevents an unnoticed typo from launching another account.

### Offline menu preview

Run `ccenv preview --require-selector /work/team/.ccenv --json` from the
workspace or a subdirectory. Both flags are required. The selector must be
the exact nearest physical selector that a bound `run` accepts. The command
requires named launches and preserves their order.

```json
{"choices":[{"name":"local","home":"/home/me/.claude-team","route":"","model":"","models":{},"gateway":false}]}
```

`home` is the registered configuration directory. `gateway` indicates gateway
token authentication. Proxy choices report their selected route, startup
model and configured role mappings after applying the local role catalogue.
Only concrete route-prefixed Claude IDs can be shown. Missing optional roles
are omitted. An invalid choice stops the whole preview before output.

Preview reads local configuration only. It does not open key files, query
account membership, verify logins, check availability or start Claude. It
never returns account emails or proxy endpoints. Run repeats selector checks
and performs the usual authentication and preflight.

### Folder proxy settings

A `.ccenv` can also contain one JSON object:

```json
{
  "profile": "rarebit",
  "proxy": {
    "url": "http://127.0.0.1:18321",
    "api_key_file": "~/.config/ccenv/keys/rarebit",
    "model": "claude-sonnet-4-6",
    "timeout_seconds": 6,
    "fallback_urls": ["https://backup-gateway.example"]
  }
}
```

The nearest selector wins as a whole. A child one-line selector chooses direct
login and does not inherit its parent's proxy. An explicit `--profile` override
also chooses the registered direct profile without inheriting folder settings.
Unknown JSON fields, invalid profiles, malformed settings, and multiple JSON
objects stop selection. Key paths may be absolute, start with `~/`, or be
relative to the selector's directory. The key file must be a regular file with
no group or other permissions, containing one nonempty key of at most 4096 bytes.
Inline keys are not accepted.

Proxy URLs require HTTPS or loopback HTTP and cannot contain embedded
credentials, a query, a fragment, or a trailing `/v1`. The preflight sends the
client key to `GET <url>/v1/models`, refuses redirects, and requires a nonempty
model catalog. An optional `model` must be advertised by that catalog. The
preflight timeout defaults to three seconds and accepts values from one to 30.
`fallback_urls` is optional. ccenv checks the primary `url` first, then each
backup in order until the selected model route is available. The successful
URL is passed to Claude Code for that launch. Every backup must meet the same
HTTPS or loopback-HTTP rule as the primary, and redirects are never followed.
This handles a site outage or a slow preflight without changing the selected
pool or account route.

On success, ccenv launches Claude with the selected config directory,
`ANTHROPIC_BASE_URL`, `ANTHROPIC_AUTH_TOKEN`, and the optional `ANTHROPIC_MODEL`.
Gateway-token mode does not check the local login. The `claudeai` mode checks
the selected account's native login and uses a custom gateway header instead
of `ANTHROPIC_AUTH_TOKEN`, as described below. The client key authenticates
to the configured endpoint; the gateway owns upstream account selection. A
successful catalog request does not prove a particular upstream identity,
available quota, or successful inference.

On a connection, HTTP, catalog, or model failure, ccenv opens `/dev/tty` and
offers a direct launch with the selected account's email and organization. When
`proxy.auth_profile` is set, the offer uses that registered same-identity login.
Only a complete `y` or `yes` response accepts. Blank input, no, EOF, and a
missing terminal stop the launch. Piped Claude input is never used for consent.
The accepted direct launch follows the usual pin check and carries no proxy
settings. Invalid configuration and unreadable key files fail without prompting.
`--direct` skips proxy preflight and uses the same verified direct launch,
including `proxy.auth_profile` when configured.
`--account NAME` also works through a folder proxy. When NAME differs from the
config profile, `model`, the `sonnet`, `opus`, and `haiku` defaults, and `fable`
when set must use the config profile's route prefix, such as `sidekick/claude-opus-5-5`. ccenv replaces that
prefix with NAME and verifies the resulting models against the gateway catalog.
Without a `fable` route, the override clears any inherited
`ANTHROPIC_DEFAULT_FABLE_MODEL`, which would still name the folder's account.
The override covers startup, Opus/Sonnet/Haiku/Fable aliases, and the Sonnet subagent
default. It preserves the endpoint, key file, and workspace settings. In
`claudeai` mode, it checks NAME's local identity pin; the split config overlay
also uses NAME's account cache and credential directory. Gateway-token mode
still does not check the local login. Direct fallback uses NAME's pinned login.
Missing or unscoped model settings stop an account override without prompting.
The gateway must provide account-scoped aliases matching the profile names;
ccenv cannot establish their upstream identity from the catalog.
A JSON `.ccenv` can set a top-level `"account": "NAME"` to make that override
the folder's default, so every launch behaves as if it passed `--account NAME`
while keeping the `profile` config directory. An explicit `--account` still
wins, and `--profile` ignores the folder default. NAME must be a registered
profile, or selection stops. `proxy.auth_profile` applies only when the account
is the config profile itself. `ccenv current` names the folder account.
`--proxy-route NAME` uses the same complete model-prefix rewrite without a
registered local account. It preserves the folder's authentication mode.
In `claudeai` mode it verifies the selected local login and sends a separate
gateway client key as `x-api-key`, without setting `ANTHROPIC_AUTH_TOKEN`.
In gateway-token mode it does not check a local login. The local Claude Code
identity can differ from the gateway's upstream account; verify the serving
credential using gateway counters.
`--gateway-auth` with `--proxy-route NAME` changes this one launch to
gateway-token mode even when the folder uses `claudeai`. It skips local login
verification and `proxy.auth_profile`, rejects inherited custom headers, and
uses `ANTHROPIC_AUTH_TOKEN` for the gateway client key. Claude Code's plan
usage bars are unavailable in this mode; its session cost is an estimate.
It requires a folder proxy, a valid route name, and catalog entries for every
rewritten model. It cannot be combined with `--account`, `--direct`, or
`--ignore-pin`. On proxy failure or quota limits it stops without offering
direct fallback. The gateway must bind NAME exclusively to the intended
upstream credential; ccenv cannot verify that binding from the model catalog.
It ignores the folder's default `account` for this proxy-only launch.
`--ignore-pin` requires `--direct` in a proxy-configured folder.
Caller credential and gateway environment overrides remain prohibited in both
modes. Proxy settings do not apply to Claude Desktop.

`ccenv proxy-only on` stores `proxy_only: true` in the global ccenv config.
When enabled, every Claude Code launch requires a folder proxy and uses its
client token for gateway authentication regardless of the folder's `auth_mode`.
Local Claude login verification, account-cache splits, and direct fallback are
disabled. `--direct` and `--ignore-pin` are rejected; `ccenv add`, `login`, and
`refresh` cannot create or update local login pins. A failed gateway preflight
stops the launch. `ccenv check` reports that local pins are inactive; it does
not claim to check every workspace proxy. `ccenv proxy-only off` restores the
folder's configured behavior. Claude Desktop is outside this policy.

### Folder launch menu

A JSON `.ccenv` may add `launches` to list the launches allowed from that
folder. Each entry has a unique `name` and exactly one of `account` (a
registered local profile) or `proxy_route` (a gateway route).
`gateway_auth: true` is valid only with `proxy_route` and selects the gateway
client token without a local Claude login. `launches` and a top-level
`account` cannot be combined. For example:

```json
{
  "profile": "sidekick",
  "launches": [
    {"name": "jaryl", "account": "sidekick"},
    {"name": "ryan", "proxy_route": "sidekick-ryan", "gateway_auth": true}
  ],
  "proxy": {
    "url": "https://gateway.example",
    "api_key_file": "~/.config/ccenv/keys/sidekick",
    "auth_mode": "claudeai",
    "model": "sidekick/claude-opus-5-5",
    "default_models": {
      "opus": "sidekick/claude-opus-5-5",
      "sonnet": "sidekick/claude-sonnet-4-6",
      "haiku": "sidekick/claude-haiku-4-5-20251001"
    }
  }
}
```

A home-level `.ccenv` can be a global pool picker for directories under that
home. A route choice may set `profile` to use another registered config home,
while retaining the home selector's proxy endpoint and key. Its proxy model and
defaults use the home selector's top-level `profile` route prefix; ccenv rewrites
them to the chosen `proxy_route`. A closer workspace `.ccenv` takes precedence.
For example, `~/.ccenv` can include
`{"name":"sidekick","profile":"sidekick","proxy_route":"sidekick-pool","gateway_auth":true}`
alongside a Family default profile and proxy. `ccenv current` shows each choice's
actual config home before launch.
Set `"home_selector": true` in the global config to also use `~/.ccenv` when
running outside the home tree and no closer `.ccenv` exists. If the home
selector is enabled but missing, selection stops instead of silently launching
the global default.

With multiple launches, `ccenv run --` opens a compact menu on `/dev/tty` before
contacting the proxy. Up and down arrows (or `j` and `k`) highlight a choice;
Enter launches it and `q` cancels. The detail panel shows the selected config
home, actual Claude config directory when a split overlay is needed, secure
storage home, authentication source, proxy route, and model.

For `*-pool` and `*-fallback` routes, ccenv also reads the gateway's
`/v1/pool-status` endpoint to show current account labels in the menu. If the
status call fails, the menu says the membership is unavailable and the chosen
route is still checked normally at launch. A terminal without
cursor controls uses the numbered line prompt, where a blank answer cancels.
Without an interactive terminal, selection
stops and names the available `--choice` values. A single launch is selected
automatically. `ccenv run --choice NAME --` selects one by name without a
terminal and prints the same launch details. An explicit `--profile`,
`--account`, or `--proxy-route` bypasses the folder menu. Unknown or invalid
choices stop the launch. For a direct launch, supply an explicit `--account`
or `--profile` with `--direct`; direct and pin-bypass flags do not combine with
the menu. `ccenv current` lists the configured choices and their directories.

To require the gateway for a workspace, use a `proxy_route` launch with
`gateway_auth: true` even if it has just one choice. An explicit route stops
on gateway failure rather than offering a direct local login.

This preflight happens at process launch. ccenv replaces itself with Claude and
cannot switch a running session if the proxy fails later.

## Profile registration

`ccenv add NAME DIR` requires an existing directory and a logged-in `claude.ai` account. It runs `claude auth status --json` with `CLAUDE_CONFIG_DIR=DIR` and records the reported email and organization ID. The original directory stays in place. `ccenv refresh NAME` records a new identity after an intentional login change. `ccenv login NAME` signs NAME in: it runs `claude auth login` with `CLAUDE_CONFIG_DIR` and `CLAUDE_SECURESTORAGE_CONFIG_DIR` both set to the profile directory, as a launch selects them, then checks `claude auth status --json` against the pin and fails, without changing it, if a different account signed in. Claude Code documents [`CLAUDE_CONFIG_DIR`](https://code.claude.com/docs/en/env-vars) for running multiple accounts side by side.

The generated user config is JSON at `~/.config/ccenv/config.json` on Linux, or under the directory returned by the OS user-config lookup. `XDG_CONFIG_HOME` affects that default path. `CCENV_CONFIG` can point to another file. For example:

```json
{
  "default": "personal",
  "claude_plugin_dirs": ["/home/alice/plugins/pool-usage"],
  "profiles": {
    "personal": {
      "dir": "/home/alice/.claude-personal",
      "email": "alice@example.com",
      "org_id": "example-org-id"
    }
  }
}
```

This file contains account identifiers and paths, but no login tokens. New config files are created with mode `0600`. Credentials remain managed by Claude Code in each profile directory.
`claude_plugin_dirs` is optional. Each absolute or `~/` directory is passed to
Claude Code as `--plugin-dir` on every `ccenv run`, including gateway launches.
Missing directories stop the launch so a requested local plugin is not silently
omitted. Desktop launches do not use this option.

A profile may point at Claude Code's default directory, `~/.claude`. Claude
keeps that directory's account cache at `~/.claude.json`, outside it, and reads
`<dir>/.claude.json` instead whenever `CLAUDE_CONFIG_DIR` names a directory,
even `~/.claude`. In that layout the login still works but the account email and
organization read as empty. `ccenv` therefore leaves `CLAUDE_CONFIG_DIR` and
`CLAUDE_SECURESTORAGE_CONFIG_DIR` unset for the default directory, for both the
identity check and the launch. A split launch whose config is the default
directory seeds its overlay from `~/.claude.json`.

## What happens on launch

1. Resolve the profile using the order above.
2. Stop if a known API-key, OAuth-token, gateway, or cloud-provider variable is set in the caller's environment.
3. Run `claude auth status --json` for that profile, with a ten-second timeout.
4. Require a logged-in `claude.ai` account. Unless `--ignore-pin` was passed, require its email and organization to match the selected account profile's pin.
5. If config and credential profiles differ, prepare a private overlay in the ccenv cache. Copy the config profile's `.claude.json` preferences into it, replace `oauthAccount` with the credential profile's cached identity or remove it when missing, omit credential files, and symlink other config entries to the selected config profile. This keeps settings, plugins, memories, and history shared while writes to Claude's mutable account cache remain isolated. Claude can create an entry in the overlay itself while the config profile has none of that name. When the config profile later gains the entry, a known runtime cache (`.last-cleanup`, `mcp-needs-auth-cache.json`, `sessions`, `state`) is moved to `ccenv/displaced/<overlay>/<time>/` in the ccenv cache and replaced by the link; any other overlay file that is not a link stops the launch. Set `CLAUDE_CONFIG_DIR` to that overlay and `CLAUDE_SECURESTORAGE_CONFIG_DIR` to the credential profile, then execute Claude Code with the supplied arguments. If the profiles match, use the config profile directly.

By default, the config and account profiles are the same. `--profile NAME`
chooses a config profile; `--account NAME` chooses which registered profile's
credentials and identity pin to use for one launch. The `--account` mode needs
Claude Code 2.1.215 or later. It uses the undocumented
`CLAUDE_SECURESTORAGE_CONFIG_DIR` feature, described in this
[upstream documentation request](https://github.com/anthropics/claude-code/issues/79223).
The overlay's account display metadata comes from the credential profile, so
`/status` identifies the selected account while the user settings still come
from the config profile. Neither source profile's account cache is modified.

When `claude` on `PATH` is a symlink to `mise`, `ccenv` resolves the installed
Claude Code binary using `mise which claude` before the auth check and launch.
Running the shim itself would reapply the project's `mise.toml` environment and
could overwrite the selected `CLAUDE_CONFIG_DIR`. `CCENV_CLAUDE_BIN` remains an
explicit executable override.

The environment check covers `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL`, `CLAUDE_CODE_OAUTH_TOKEN`, `CLAUDE_CODE_OAUTH_REFRESH_TOKEN`, and the listed `CLAUDE_CODE_USE_*` cloud-provider switches in the source. Other Claude settings, including project settings and managed settings, are resolved by Claude Code itself.

`ccenv check` checks every registered profile and reports identity mismatches. Among profiles that pass verification, it also reports names that share the same email and organization. Duplicate identity is a warning rather than a failure because it can be intentional.

`--ignore-pin` bypasses the identity comparison for one launch only. It prints
the account Claude reports before launching, even when that account matches the
saved pin. It does not change the login, the saved pin, or the selected config
directory. Without the flag, the selected profile's pin remains mandatory.

## Claude Desktop

`ccenv desktop` uses the same selection order as `ccenv run`, and the same
environment check. It launches `claude-desktop` (or `CCENV_DESKTOP_BIN`) with
`--user-data-dir` set to the profile's `desktop_dir`, or to
`$XDG_DATA_HOME/ccenv/desktop/NAME` when none is set. It also sets
`CLAUDE_CONFIG_DIR` and `CLAUDE_SECURESTORAGE_CONFIG_DIR` to the profile
directory. It drops the variables a running Claude Code session exports
(`CLAUDECODE`, `CLAUDE_PID`, `CLAUDE_CODE_SESSION_ID`,
`CLAUDE_CODE_MESSAGING_*`, and similar), so a launch from a Claude Code terminal
does not leak that session into Desktop. Desktop passes its own login to Code-tab
sessions as `CLAUDE_CODE_OAUTH_TOKEN`; the profile directory supplies their
settings, memory, plugins, and history. Arguments after `--` reach Desktop
unchanged, except that a caller-supplied `--user-data-dir` is refused. The packaged app deletes
`CLAUDE_USER_DATA_DIR` from its environment at startup, so the command-line
switch is the supported lever.

Electron takes its single-instance lock inside the user data directory. A
second launch of a running profile therefore forwards its arguments, including
a `claude://` link, to that profile's window and exits. Launches of different
profiles run side by side. `ccenv` reads the lock symlink
(`SingletonLock -> HOST-PID`) to report whether a profile is running; a lock
from another host or a dead process does not count.

Desktop signs in on its own and offers no command that reports the signed-in
account, so a Desktop launch does not check the profile's pin.

On Linux, `ccenv desktop` replaces itself with Desktop, so a launcher's process
becomes the app. On macOS it finds `Claude.app/Contents/MacOS/Claude` in
`/Applications` or `~/Applications` unless `CCENV_DESKTOP_BIN` is set, and
starts Desktop in a new session (`setsid`) before exiting. Desktop quits on
`SIGHUP`, so this keeps it alive when the launching terminal closes. `open -a`
would also detach, but LaunchServices does not pass the environment that
carries `CLAUDE_CONFIG_DIR`.

`ccenv desktop handle [ARGS...]` is the launcher's entry point. Without a
`claude://` argument it launches the selected profile. With one, it picks a
profile in this order:

1. the only profile whose Desktop is running;
2. among several running profiles, the one ccenv launched most recently, then
   the global default, then the first by name;
3. with none running, the most recently launched profile, then the global
   default.

`ccenv desktop install` refuses to replace a `com.anthropic.Claude.desktop`
in `$XDG_DATA_HOME/applications` that it did not write. Entries it writes carry
`X-Ccenv-Managed=true`, which `install` and `uninstall` require before they
remove a file.

## Limits

- A profile's pinned identity proves what Claude Code reported when you registered or refreshed it. It cannot establish that you chose the right account at that moment. Inspect the output from `add`, `refresh`, and `check`.
- The `cc` function is for interactive Bash shells. Scripts can call `ccenv run -- ...` directly. GUI integrations that invoke `claude` themselves do not automatically use `ccenv`.
- Desktop logins are not pinned. A Desktop profile signed in to the wrong account is caught only by looking at Desktop's settings.
- `claude://` routing is a guess when more than one profile is running. Start sign-ins one profile at a time.
- On macOS, `claude://` links reach the app bundle directly, so `ccenv` cannot route them at all. Sign in with only the target profile's Desktop running.
- `ccenv` selects accounts at process launch. It does not switch a running Claude session or rotate accounts on usage limits.
- Profile directories isolate user-level data as supported by `CLAUDE_CONFIG_DIR`; project and managed settings may still apply to the same working directory.

### Shared model roles for pooled launches

To opt in, provision `model-roles.json` beside the ccenv config file
(`~/.config/ccenv/model-roles.json` on Linux by default). This also follows
`CCENV_CONFIG` when set. Existing selectors stay unchanged. Removing the file
restores selector defaults on the next launch.

For routes ending in `-pool` or `-fallback`, ccenv replaces all four alias
defaults with the approved IDs under the selected route. If the selector's
startup model matches one old default, startup follows that role. Multiple
matches stop the launch. A distinct startup pin stays in place. Explicit Claude
arguments such as `--model fundbright-pool/claude-opus-5-5` pass through unchanged.

Provision the authenticated Family `GET /v1/model-roles` response as a local
snapshot. For example, a version 1 file could contain

```json
{
  "version": 1,
  "revision": 1,
  "roles": {
    "opus": "claude-opus-5-5",
    "sonnet": "claude-sonnet-4-6",
    "haiku": "claude-haiku-4-5-20251001",
    "fable": "claude-fable-5-1"
  }
}
```

Use a user-owned regular file (recommended mode `0600`) and replace it
atomically. Symlinks, group or other write access, files over 16 KiB, duplicate
or unexpected fields, nonpositive or noninteger revisions, and incomplete,
aliased or route-prefixed model IDs stop pooled selection. The provisioner
owns authentication and revision freshness. ccenv reads one local snapshot
per selector and never fetches roles or stores a catalogue credential.

The existing selector prefix checks still apply. Previews, gateway model
checks, picker settings, Sonnet subagents and configured fallback share the
same snapshot. A selector without a Fable default also receives the catalogue's
Fable mapping. Direct launches and ordinary account routes keep their existing
settings. A pinned launch still requires the exact nearest selector.

### Account model defaults on a shared gateway

The optional `proxy.default_models` object maps `sonnet`, `opus`, `haiku`, and
`fable` to advertised model IDs, such as `sidekick/claude-sonnet-4-6`. ccenv sets
the corresponding `ANTHROPIC_DEFAULT_*_MODEL` variables for proxy launches. When
`sonnet` is set, `CLAUDE_CODE_SUBAGENT_MODEL` uses that value too. Set `fable` on
a gateway that serves bare model IDs from another account: without it, Claude
Code's `fable` alias sends the bare ID. All configured
model IDs must appear in the preflight catalog. These defaults override inherited
values only for the proxy process; direct fallback does not receive them.
For prefixed model IDs, ccenv also passes Claude a `modelOverrides` setting. This
routes full model IDs selected in the `/model` picker to the same advertised
gateway IDs.

Account aliases route requests within one gateway. They prevent ordinary model
and subagent selection from switching accounts, but are not a security boundary:
a caller with the gateway key can deliberately request another account's alias.
The gateway must keep restricted credentials out of its unprefixed model pool.

### Preserve a claude.ai login through a gateway

Set `proxy.auth_mode` to `"claudeai"` when the gateway accepts a separate
`x-api-key` header and routes to the intended Claude account. ccenv verifies the
local claude.ai email and organization pin before launch, sets
`ANTHROPIC_BASE_URL`, and sends the gateway key through
`ANTHROPIC_CUSTOM_HEADERS`. It does not set `ANTHROPIC_AUTH_TOKEN` or
`ANTHROPIC_API_KEY`, allowing Claude Code to retain its native subscription
identity and organization features. An inherited `ANTHROPIC_CUSTOM_HEADERS`
value is rejected in this mode to prevent conflicting authentication headers.

`proxy.auth_profile` can name another registered profile with a valid login for
the same pinned email and organization. Proxy and direct launches use that
profile's credential directory and an isolated account-cache overlay, while
preserving the selected workspace settings. Proxy launches retain the workspace's
model routes. Credentials are never copied.
An explicit `--account` for a different account uses that account's own login
instead. `auth_profile` is accepted only in `claudeai` mode.

The default `"gateway"` mode continues to use `ANTHROPIC_AUTH_TOKEN` and needs
no local login while the proxy is available. A native login reported by Claude
Code does not verify a gateway's billing policy or serving account; the gateway
operator must independently verify upstream credentials and account routing.

See [Anthropic's gateway subscription behavior](https://code.claude.com/docs/en/gateways#subscriptions-and-gateways).

### CLIProxyAPI quota diagnostics

Set `proxy.provider` to `"cliproxyapi"` in a folder selector, or pass
`--proxy-provider cliproxyapi` to `ccenv local` with the proxy URL and key file.
Other providers omit this field.

CLIProxyAPI can hide registered models while an account is cooling down.
When a configured model is absent, ccenv sends a token-count request to
`/v1/messages/count_tokens` using the regular gateway client key. This request
produces no generated response. Healthy catalogs need no additional request.
The diagnostic has the same timeout and redirect restrictions as the catalog
request. No management key is needed.

A structured rate-limit response reports the account and gateway retry time,
when supplied. For a selected gateway-auth `-pool` launch, ccenv may use a
matching, explicitly configured `-fallback` launch instead. Both launches must
use the same config profile and gateway-auth setting, and all configured models
must be advertised on the fallback route. ccenv prints the change before Claude
starts. Each new launch rechecks the pool and returns to it when available.
An explicit `--proxy-route` does not opt into this behavior.

Without that matching fallback, ccenv stops without offering direct fallback
because the same subscription is still limited. The retry time is a gateway
estimate, not proof that quota has reset. Wait or explicitly choose another
configured account:

```sh
cc --account family --model opus
```

Missing routes, unsupported diagnostics, and gateway outages still follow the
normal direct-fallback rules. A missing model can trigger the configured
gateway fallback even when CLIProxyAPI does not return a structured cooldown
diagnostic. ccenv does not automatically change local login accounts.

## Selector-bound launches

Launchers can use `ccenv run --require-selector /work/team/.ccenv --choice pool --`.
The path must name the nearest regular selector in the physical working directory
ancestry. Missing files, symlinks (including dangling nearer ones), profile or
pin bypass overrides and inherited `ANTHROPIC_CUSTOM_HEADERS` stop the run.
There is no home or global fallback. This binds a path, not its contents or an
account policy. The caller must trust the selector and its containing directory.
Normal named choices, account checks and proxy rules still apply.
