# miniapp-studio-ui

Server-rendered Studio Developer Workspace (Roadmap A). One
page per project: live B0–B5 milestone strip, three activity
buckets (Needs you / Running quietly / Done today), inline
evidence, and a live instruction composer relaying to Studio's
intake endpoint (the UI itself holds no write privileges).

Implementation plan and contracts live in the Studio repo:
`../miniapp-studio/plans/prompt80/` (`prompt_plan.md`,
`contract-map.md`, `ui-contract.md`).

## Run

```sh
task run
# → open http://127.0.0.1:8081/ in a browser (localhost default)
```

Bare: the app DSN composes from the established bind/serve files
(`dev.dsn` + `dev-serve.json` + `app-role.pw`, like Studio `dev
serve`), and loopback browsers log in automatically from the
minted session file — the server sets its own strict cookie
(HttpOnly + Secure + SameSite=Lax). No manual step.

Environment (all optional): `STUDIO_UI_LISTEN` (default
`127.0.0.1:8081`), `STUDIO_UI_DATABASE_URL` or
`STUDIO_UI_DATABASE_URL_FILE` (explicit DSN overrides composition),
`STUDIO_UI_CEREMONY_BASE` (default `http://127.0.0.1:8080` —
Studio origin for approval links), `STUDIO_UI_STUDIO_BASE`
(default: ceremony base — Studio origin the composer relays to).
Secrets never log.

Composer: the form posts to `POST /p/{id}/intake` (the only POST
route; everything else still 405s). The server checks session,
project, CSRF, and sizes, then relays to Studio
`POST /v1/intake/submit` with the operator token as bearer.
Acceptance renders only from Studio's receipt; refusals and
outages render explicit outcomes with safe retry (details
below). Studio must be serving (`task dev:serve` in Studio) and
the tenant needs a budget envelope (`task dev:seed-ui` ensures a
dev one).

## How the composer works

When you type an instruction and click Send instruction:

1. **Your browser POSTs the form** — instruction text, a CSRF
   token, and a one-time UUID key minted when the page rendered —
   plus your session cookie. No JavaScript; a plain form POST.
2. **The UI server checks everything before touching Studio:**
   session valid, project on your tenant's list, CSRF match,
   well-formed key, non-empty instruction under 32KiB. Anything
   wrong stops here with an explicit page. It also takes your
   first non-empty line as the title (capped at 200 bytes).
3. **The UI relays to Studio server-side**, POSTing the
   instruction to Studio's `POST /v1/intake/submit` with your
   cookie token as a bearer credential. The token travels only
   in that server-to-server header — it never appears in HTML —
   and the UI itself never writes to the database.
4. **Studio validates independently and writes the intent.** It
   re-resolves your token (never trusts the UI's word),
   requires a budget envelope and a project in your tenant,
   then inserts the intent, freezes its contract + digest, and
   audits — atomically. Your UUID key makes repeats converge
   instead of duplicating: Studio answers with a receipt
   (intent id, digest, state, duplicate or not).
5. **The UI renders only what Studio confirmed.** A good receipt
   becomes "Instruction accepted" with the intent reference (or
   "Already recorded" on a repeat). A refusal names its cause
   and remedy with a safe retry form; if Studio is unreachable,
   the page says plainly the outcome is unknown and the same
   retry converges instead of duplicating.

What to expect: acceptance in a second or two, and the new
intent under Running quietly on your next page load, flowing
through Studio's normal intent lifecycle from there.
Double-clicks and refresh-resubmits are safe (same key,
converges). A stale tab answers 403 — reload and resend.

## Test

```sh
task check      # gofmt + vet + build
task test       # unit suite (live pg leg skips without TEST_PG_DSN)
task test:live  # full suite incl. live leg on a disposable local PG18
```

## Integration gate (owner terminal)

```sh
task ui:session-mint   # once per session; bare — identity and DSN resolve from established files
task gate:integration  # bare; writes versioned evidence, prints the transcript path
```

Both are owner-terminal only. The gate submits nothing and
cannot mint: it runs SELECTs and HTTP GETs plus refusal-probing
POSTs (anonymous and CSRF-less submits, which must die with 401 /
403 before any relay), then verifies row counts are unchanged.
All secrets stay in their established
`$HOME/.config/miniapp-studio/` files (0600); nothing
is typed, pasted, or transcribed, and the transcript is
leak-checked before it is kept. Full gate plan:
`../miniapp-studio/plans/prompt80/integration-gate.md`.

## Auth model

Browsers present a `studio_session` cookie holding an
owner-provisioned operator token, validated through Studio's
`studio.session_lookup`. This server never mints sessions:
operator session issuance (F1) stays an open Studio decision.
Approval decisions complete in Studio's localhost ceremony via
per-item deep links. Mutation surface: exactly one POST route
(`/p/{id}/intake`, session + project + CSRF guarded, relaying to
Studio); every other POST is 405, and UI database transactions
stay read-only (asserted live by the gate).

## Layout

- `cmd/studio-ui/` — entrypoint and env config.
- `cmd/gate/` + `internal/gate/` — integration acceptance runner
  and checks.
- `cmd/session-mint/` — owner-terminal session mint helper.
- `internal/ui/` — view mapping (`view.go`), reader interface and
  page assembly (`reader.go`), pgx reader (`pgx.go`), HTTP server
  + composer relay (`server.go`), milestone derivation
  (`gates.go`), templates (`templates.go`).
- `internal/ui/testdata/pgtest_schema.sql` — mirrored Studio DDL
  for the integration leg (kept in sync by hand; drift fails
  loudly in `task test:live`).
- `scripts/test-live.sh` — disposable-PG live-leg runner.
