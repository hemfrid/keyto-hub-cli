# keyto

The Keyto CLI — clone a Keyto Hub project to your machine and push your work
**through the Hub**, with no GitHub account needed. The Hub authenticates you
(SSO), mints a short-lived per-repo token server-side, and relays your `git push`
to GitHub as the single Keyto GitHub App.

## Install

**macOS / Linux**

```sh
curl -fsSL https://raw.githubusercontent.com/hemfrid/keyto-hub-cli/main/install.sh | sh
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/hemfrid/keyto-hub-cli/main/install.ps1 | iex
```

Both installers download the latest release binary for your platform, **verify it
against the published sha256 checksums**, and put `keyto` on your PATH. Pin a
version with `KEYTO_VERSION=vX.Y.Z`; override the location with
`KEYTO_INSTALL_DIR` (macOS/Linux).

## Usage

```sh
keyto auth              # sign in via your browser (Keyto SSO) — stores a credential locally
keyto checkout <name>   # clone a project and wire git to push through the Hub, then cd into it
keyto start             # boot the project locally: prereqs → env sync → docker compose → migrate → npm run dev
keyto doctor            # diagnose local prerequisites and print how to fix them
keyto update            # update keyto in place to the latest release
```

The everyday loop is **`keyto checkout <project>` → `keyto start`**:

- **`keyto checkout`** clones the project via the Hub git proxy, wires the git
  remote / credential helper / your commit identity, and (with shell
  integration) drops you into the directory. With no argument it lists your
  projects; run inside an existing checkout it re-wires it. Re-wiring checks
  the folder's `.keyto/project.json` against your Hub projects, so it needs the
  Hub reachable; a marker whose org/repo isn't one of your projects, or whose
  `hub_url` isn't the Hub you're signed in to, is refused and nothing is
  changed. If you're standing
  at the root of a plain git clone of the selected project (cloned outside
  keyto — HTTPS or SSH remote), it offers to **adopt it in place** [Y/n]
  instead of cloning a duplicate: it writes the `.keyto` marker and points
  `origin` at the Hub proxy, never touching your working tree. Declining falls
  back to the normal clone flow. If git is missing it guides you through
  installing it first. The marker is written without following links: a repo
  that ships `.keyto` or `.keyto/project.json` as a symlink is refused.
- **`keyto start`** brings the project up on your machine with one command. It
  runs the same preflight as `keyto doctor` — **git, the Docker engine + daemon,
  the Docker Compose v2 plugin, and Node ≥20.9** (Node ≥22 on a Workers repo) —
  and offers consent-gated
  installs of anything missing (Linux Node via NodeSource, macOS via brew/nvm,
  Windows via winget; only after you confirm). It warns on a low Linux inotify
  watcher limit (which can break `next dev` hot reload), then runs
  `keyto env sync`, `docker compose up -d --wait`, your `migrate` script (when a
  database is up), `npm install` (if needed), and finally `npm run dev` in the
  foreground. Once the dev server is listening it **opens the app in your
  browser** (`http://localhost:3000`, or `$PORT`). Flags: `--no-sync`,
  `--no-migrate`, `--no-install`, `--yes` (auto-confirm prereq installs),
  `--no-open` (don't open the browser).

> **Each project is its own Docker run.** `keyto env sync` writes
> `COMPOSE_PROJECT_NAME=<project>` plus deterministic per-project host ports
> (`POSTGRES_PORT`/`REDIS_PORT`/`MYSQL_PORT`) into `.env`, so every project gets
> its **own** containers, volume and network — `<project>-postgres-1`, not a
> shared `keyto-app`. This is why the project's database is created reliably
> (a shared volume only honors `POSTGRES_DB` on its first init) and lets two
> projects' stacks run side by side. On the rare port clash, override e.g.
> `POSTGRES_PORT` in `.env.local`.

> **Workers projects run without Docker.** A repo with a `wrangler.json` (or
> `wrangler.jsonc`) at its root is a Workers project (from
> `hemfrid/keyto-hub-workers-template`), and `keyto start` runs a shorter loop
> for it: the preflight checks **git and Node ≥22 only** (no Docker, no
> Compose; wrangler 4 refuses Node below 22), `keyto env sync` writes
> **`.dev.vars`** instead of `.env`, `~/.npmrc` gets your keyto credential
> for the Hub's `@hemfrid` package lane (below), there
> are no backing services to start (D1 and KV run inside wrangler), `npm run
> migrate` applies the D1 migrations locally whenever the script exists, and
> `npm run dev` starts `wrangler dev`.
>
> For a Workers repo, `keyto env sync` takes the key list from the committed
> **`.environments`** file (every entry except `platform-auto` and `skip`),
> fetches the values from the Hub (UAT by default), drops every `KEYTO_*` key
> (the platform sets those), and ends the managed part with
> `KEYTO_DEV_USER=1`, which signs you in as the local dev user. The dev user
> is refused when any other `KEYTO_*` key is present, so keep them out of the
> file. For your own local values, end `.dev.vars` with the line
> `# local overrides below` and put them under it: every sync keeps that
> section as it is (a `KEYTO_*` line there is removed, with a note). Values
> are quoted the way wrangler's dotenv reads `.dev.vars`, so a JSON key, a
> Windows path or a tab reach the app unchanged; a value no quoting can carry
> exactly (one that needs `'`, `` ` `` and `"` at once, for example) is left
> out, with a note naming the key. A `.dev.vars` that env sync didn't write is
> saved to `.dev.vars.keyto-backup` (then `-2`, `-3`, …) before it is
> replaced. `keyto env sync` refuses a
> `.env` or `.dev.vars` that is a symlink or not a regular file, so a cloned
> repo can't redirect your secrets elsewhere.
>
> A Workers repo depends on the private `@hemfrid/workers-*` packages, which
> the Hub serves at `<hub>/api/npm/` to anyone signed in with keyto (no GitHub
> token needed). Before `npm install`, `keyto start` keeps one line in your
> npm user config (`~/.npmrc`, or `$npm_config_userconfig`):
>
> ```
> # keyto-managed begin: @hemfrid package lane (keyto start rewrites the lines up to the end marker)
> //hub.keytolabs.com/api/npm/:_authToken=<your keyto credential>
> # keyto-managed end
> ```
>
> That line only says which token npm sends to the Hub's `/api/npm/`; it maps
> no registry, so other repos' `@hemfrid` packages (GitHub Packages) resolve
> exactly as before. The project's own `.npmrc` maps no `@hemfrid` scope either
> (on purpose: CI installs the same packages from GitHub Packages). So
> `keyto start` passes the scope itself: the `npm install` it runs gets
> `--@hemfrid:registry=<hub>/api/npm/` on its own command line. A hand-run
> `npm ci` needs that flag too (for example
> `npm ci --@hemfrid:registry=https://hub.keytolabs.com/api/npm/`), or your own
> `@hemfrid:registry=` line pointing at the Hub.
> v0.9.x wrote a user-wide `@hemfrid:registry=` line inside the same markers;
> `keyto start` removes it (that line only, even when you're signed out).
>
> Only the lines between the markers are keyto's: every other line stays as
> it is, and a new credential (after `keyto auth --force`) replaces the token
> in place on the next `keyto start`. The file is written 0600 through a temp
> file and a rename, and the token is never printed. keyto writes no
> credential when the Hub doesn't serve the lane yet (it asks first, without
> your credential), when you aren't signed in (it prints a tip and the boot
> carries on), or when `~/.npmrc` is a symlink (it prints the line to add to
> the real file yourself). Once you've added it, `keyto start` reads it through
> the link, never writing to it, and passes the scope flag as usual. Next.js
> repos never touch `~/.npmrc`.

Then edit locally (with Claude Code, your editor, whatever) and `git push` — it
flows through the Keyto Hub to GitHub.

### `keyto env set`

The write counterpart to `keyto env sync`: create or update environment
variables in **UAT** or **PROD** through the Hub (upsert — new keys are created,
existing ones overwritten). Run it from inside a checked-out project (it reads
`.keyto/project.json` for the org/repo).

```sh
keyto env set API_KEY=sk-123                 # set one var in UAT (default)
keyto env set A=1 B=2                         # set several at once
keyto env set API_KEY                         # value omitted -> hidden prompt
keyto env set DB_URL=... --env prod --allow-prod   # PROD requires --allow-prod
keyto env set API_KEY=sk-123 --app other-app # target a different project
```

- **Value input:** pass `KEY=VALUE` inline, or a bare `KEY` to be prompted for
  the value with no echo. The split is on the first `=` only, so values that
  contain `=` (base64, connection strings) are preserved. You can't mix inline
  pairs and a prompted key in one call.
- **Target project:** by default the project is the checkout you're in
  (`.keyto/project.json`). Pass `--app <name>` to target another project by name
  (resolved against your project list, the same names `keyto checkout` shows).
  With `--app` the command works from any directory, even outside a checkout.
- **PROD safety:** `--env prod` requires `--allow-prod`, and on a terminal you
  get a y/N confirmation listing the keys (never the values) before anything is
  written.
- **When the Hub refuses:** you get the Hub's reason and the keys it saved
  before it stopped, e.g. `409 Conflict (secret_recently_deleted): OTHER_KEY in
  uat was deleted recently … [already saved: API_KEY]`. A reason that contains
  one of the values you sent is left out.
- **Heads-up:** values passed inline land in your shell history — prefer the
  bare-key prompt form for secrets.

> Requires a Hub build that serves `PUT /api/cli/projects/{org}/{repo}/env/{env}/values`.

### `keyto doctor`

`keyto doctor` runs the local prerequisite diagnostics on their own — **git, the
Docker engine + daemon, the Docker Compose v2 plugin, and Node 20.9+** (git and
Node 22+ alone in a Workers repo). It is
**detect-only** (it changes nothing without `--fix`) and classifies each issue by
how it gets fixed:

- **auto** — keyto can install it for you;
- **command** — a single command you run (printed inline);
- **manual** — a multi-step human action (e.g. enabling CPU virtualization in
  BIOS/UEFI on Windows so Docker Desktop/WSL2 can start at all).

It prints an **AI-readable summary** you can paste straight into Claude or Codex
to be walked through the fixes (plus a fixability tally). Flags:

- `--json` — machine-readable output for tooling.
- `--fix` — run the auto/command fixes (consent-gated; manual items are never
  auto-run), then re-diagnose.
- `--report` / `--no-report` — upload the report to the Hub, where admins see it
  at `/admin/diagnostics`. Default-on when you're signed in; always best-effort,
  so a failed upload never changes the result.

Inside a Workers checkout (a `wrangler.json`/`wrangler.jsonc` at the root),
doctor reports `stack: workers` (also as `"stack": "workers"` in `--json`) and
skips the Docker checks, because a Workers project doesn't use Docker. It doesn't
upload that report to the Hub, which can't record a stack yet; run doctor
outside the repo to send one.

`keyto start` runs the same checks as part of its preflight, so `keyto doctor` is
mainly for diagnosing a machine before (or instead of) booting a project.

### `keyto ai`

`keyto ai` installs and keeps up to date the **AI capabilities bundle** — the
shared set of Claude Code agents, skills, hooks, and rules that every Keyto
project inherits. Content is relayed by the Hub (`/api/ai-bundle`); no GitHub
access is needed.

```sh
keyto ai init     # install the bundle into the current repo (first time)
keyto ai update   # pull a newer bundle release, preserving local edits
keyto ai status   # check whether the installed bundle is up to date
```

**`keyto ai init`** — installs the bundle into the repo you're standing in.
Requires a clean working tree (commit or stash first) so the whole install
lands as one reviewable diff. Existing files at any bundle path are **left
untouched** — the install never overwrites project-local work. After it
completes, review the diff with `git diff`, commit it, then open Claude Code
and run `/setup` to adapt the capabilities to this project's stack, commands,
and issue tracker. A partial install is fully recoverable with `git restore .`.

**`keyto ai update`** — pulls the latest bundle release and applies it using the
**conffile model**: only bundle files whose on-disk content still matches the
pinned post-install hash are updated — locally edited files are never clobbered.
Files removed from the upstream bundle that you haven't touched are deleted; files
you've edited that disappear upstream become project-owned. Requires a clean
working tree. After the command completes, review and commit the diff.

**`keyto ai status`** — shows the installed bundle tag, whether a newer release is
available, and which bundle files have been locally modified or deleted since
install. No network write; read-only.

**Repos set up with ai-capabilities' `setup.sh --bundle`** (Hub-provisioned
repos; the pin's header says "Written by ai-general-capabilities setup.sh
--bundle") are not `keyto ai`'s to change. `keyto ai update` and `keyto ai init`
refuse there, change no file and exit non-zero; `keyto ai status` says the
bundle is managed by `setup.sh --bundle`. Update such a repo the way it was
installed: with ai-capabilities' skillset-update bot, or by running
`setup.sh --bundle --yes` from an ai-capabilities checkout with its
`--source-sha` and the pin's tier, stack and tracker (all flags:
ai-capabilities `docs/bundles-and-tiers.md`).

> **Renamed:** clone+wire moved from `keyto start` to **`keyto checkout`**;
> `keyto start` is now the local boot loop. `keyto start <name>` and the old
> `keyto dev` still work for now but print a deprecation notice. After upgrading,
> re-run `eval "$(keyto shell-init)"` (or reinstall) so the shell `cd` follows
> `keyto checkout`.

By default the CLI targets the production Hub (`https://hub.keytolabs.com`).
Override with `KEYTO_HUB_URL` (e.g. to test against UAT).

### Shell integration (cd into the project)

The installer adds a small `keyto` shell function to your rc so that
`keyto checkout` drops your shell straight into the cloned project — a plain
binary can't change its parent shell's directory, so the function does the
`cd` for it. (`keyto start` runs the app in the foreground, so it streams
straight through.) Without integration, `keyto checkout` prints the `cd`
command for you to run. To add it manually (or in a new shell), source the
snippet:

```sh
eval "$(keyto shell-init)"   # add to ~/.zshrc / ~/.bashrc; fish supported too
```

## Build from source

```sh
go build -o keyto ./cmd/keyto
```

## How it fits together

- `keyto auth` → browser SSO (RFC 8252 loopback + PKCE) → the Hub issues a
  revocable, per-user credential stored `0600` in `~/.keyto/`. If your sign-in
  has expired or been revoked, `keyto checkout` / `keyto start` re-auth you
  automatically — no more `keyto auth --force`.
- `keyto checkout` → lists your projects, clones the chosen one via the Hub git
  proxy (or adopts a matching clone already in your cwd — see Usage), and
  configures the git remote, the `keyto credential` helper, and your commit
  identity.
- `keyto start` → boots the checked-out project locally: prerequisite checks
  (git/Docker/Node, consent-gated install of anything missing) → `keyto env sync`
  (writes `COMPOSE_PROJECT_NAME` + per-project host ports for an isolated Docker
  run) → `docker compose up -d --wait` → `npm install` (if needed) →
  `npm run migrate` (when a DB is up) → `npm run dev`, then opens the app URL in
  the browser (`--no-open` to skip; skipped automatically on CI/non-interactive).
  A Workers repo (`wrangler.json`) skips Docker entirely: git/Node 22+ checks →
  `keyto env sync` (writes `.dev.vars` from `.environments`, with
  `KEYTO_DEV_USER=1`) → `~/.npmrc` lane credential line → `npm install` (if
  needed) → `npm run migrate` (local D1) → `npm run dev` (`wrangler dev`).
- `git push` → the credential helper supplies the credential → the Hub authorizes
  you live against project membership → relays to GitHub as the App. Revoking your
  access at the Hub cuts pushes immediately.

`keyto auth` / `keyto checkout` / `keyto start` also check (at most once a day,
cached in `~/.keyto/`) whether a newer release exists and nudge you to run
`keyto update`.
The check is fail-silent and never runs in non-interactive sessions.

`keyto update` downloads the latest release binary for your platform, verifies
its sha256 against the published `checksums.txt`, and atomically replaces the
running executable (on Windows the old binary is moved aside, since a running
`.exe` can't be overwritten in place).
