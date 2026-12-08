# Implementation plan for `plans/prompt.md` — Complete Roadmap A Workspace

**Status:** Proposed plan — nothing changed yet. Awaiting `go`.
**Note on authority:** the prompt demands autonomous implementation
without another plan, but the user's explicit ask was to *plan*.
The user wins: this file is the plan; implementation starts only
on `go` or an explicit implement instruction.

## Goal

Deliver the finished Roadmap A Developer Workspace in
`github.com/PithomLabs/miniapp-studio-ui`: live B0–B5 gates (done),
apps↔projects mapping (to decide), completed buckets, working
instruction composer, hardened and verified — without touching
Roadmap B, weakening isolation, or duplicating Studio authority.

## Baseline reconciliation (prompt claims vs verified actual)

The prompt's §1 baseline is stale in exactly one place. Verified
this session (reads + test runs, not memory):

| Prompt §1 claim | Verified state | Effect on scope |
|---|---|---|
| Strip uses dated 2026-11-27 snapshot | SUPERSEDED by milestone 3: live derivation (`gates.go`), zero baseline copy (only negative assertions remain) | §3A is DONE — do not redo; verify only |
| SOS-only buckets (R5) | Still true: no apps↔projects join exists | §3B is real work |
| Composer disabled (no intake contract) | Still true: intake is fetch-only + Slack ingest; no submit path | §3D is real work, needs a Studio-owned contract |
| 10 minors closed, suites green | True (`minors-v1.log`, 5/5 packages) | Do not reopen |
| 2 integration residuals open | Still true | §6: fixture-ize tenant test; serve-gated click-through |
| Zero-JS, RLS, read-only, ceremony links | All true and tested | Preserve; extend, don't rework |
| Evidence paths under `plans/prompt80/` | True, in miniapp-studio (not the UI module) | Keep one tracker there; see Handoff |

Net new scope: §3B (mapping), §3D (composer), §3C-deltas
(timezone decision, mapped-data buckets), §6 (browser attempt,
residuals), §8 handoff. Everything else is verify-don't-redo.

## Non-goals

Roadmap B (R0–R8); chat product; ledger modal; pause/resume;
approval completion inside the UI; any JS framework/router/state;
new design system; business-metric dashboards; second tenants in
production; commits/branches/worktrees (owner's shared-checkout
ruling stands).

## Approach

Execute in dependency order with a decision gate before each
irreversible shape: B-spike → mapping decision → bucket completion
→ D-spike → intake-contract decision → composer → hardening →
acceptance. Each decision lands in the tracker with rationale the
same turn it is made. Steps that only need the UI module proceed
freely; any Studio-side addition (migration, contract, verb) goes
through peer coordination + explicit owner approval first.

### Key decisions (planner's, binding on execution)

| # | Decision | Rationale |
|---|---|---|
| P1 | §3A accepted as complete on evidence (`live-gates-v1.log` + code); re-verify, never rebuild | Prompt is stale here; "do not reopen completed work" wins |
| P2 | No UI-owned mapping table or intake store, ever | Prompt §3B/§3D + invariants forbid shadow state |
| P3 | Timezone stays UTC-explicit and labeled; no invented config source | No configured source exists (verified Phase 0); prompt's "configured timezone" cannot be met without inventing one — recorded deviation |
| P4 | Composer POSTs to a Studio-owned contract only; UI keeps zero write privileges | Trust boundary + read-only guarantee are load-bearing |
| P5 | Studio migration/route/verb additions need owner approval + peer notice | Cross-module ownership in a shared checkout with an active peer |
| P6 | No review subagent this run | Owner's "no review cycles" instruction wins over process skills |
| P7 | Evidence + tracker stay in `miniapp-studio/plans/prompt80/` | One tracker; UI `plans/` holds the prompt and this plan only |

## Work plan

### Phase 0 — Recover baseline (read-only, then verify)

- Re-verify shared-checkout state: HEAD, peer commits, my hunks
  intact (`dev.go` seed-ui hunks, `devseedui.*`, Taskfile target),
  both modules build, UI `task check` + `task test:live` green.
- Confirm peer protocol still holds; message on any collision.
- Gate: baseline green or BLOCKED with cause. No edits until then.

### Phase B — Apps↔projects mapping (spike → decision → build)

- B-spike (read-only): exhaustive co-reference search (any flow
  touching both an app id and a project id?), lineage history
  (`000002` vs `000055` commit context), `tools/appspecs.go`
  ownership, docs/ADRs. Timebox: one focused pass.
- Decision (executor rules, owner approves only if P5 triggers):
  (i) canonical relationship exists → use it; (ii) domain needs a
  new persistent relationship → Studio-owned migration + constraints
  (P5: owner approval + peer notice first); (iii) lineages are
  genuinely disjoint → scoped workspaces (SOS project page +
  explicit apps-excluded note), no forced mapping. (iii) is a valid
  honest outcome, not a failure.
- Build: extend reader/feed/view to mapped sources; bucket rules
  per source state vocab (no name/slug/ID-guessing); project
  switch scoping tests; migration (if any) follows Studio
  conventions with up/down + policy checks.
- Gate: mapped records appear under exactly one project in live
  self-test; cross-project/tenant probes red-then-green.

### Phase C — Buckets over mapped data

- Needs-you: mapped build/plan approvals join pending set; ceremony
  deep-links preserve tenant+project (already do).
- Running: per-source status display; health only from explicit
  signals (heartbeat/finished timestamps), never text inference;
  unknown stays unknown.
- Done: UTC-day boundary retained + labeled (P3); created/updated/
  completed stay distinct; terminal semantics preserved.
- Gate: derivation matrix tests + seeded live render per bucket.

### Phase D — Composer intake (spike → contract → build)

- D-spike (read-only): Box folder conventions + poll/lease flow,
  `prompt_bundles` lifecycle, gateway credential boundary, routes.go
  headless rule (plan2 §9) vs a machine intake endpoint, MCP submit
  paths. Deliverable: decision record naming the smallest
  Studio-owned contract (likely an operator-session-authed intake
  route or job claim that feeds the existing Box/poll machinery —
  never UI-held Box credentials, never UI direct-DB writes).
- Contract decision needs P5 approval (new Studio surface).
- Build: server-rendered POST/form with CSRF protection,
  size/validation limits, idempotency keys, durable acceptance
  reference, intake-status display; UI calls the Studio contract
  over HTTP with the operator session (same trust shape as reads).
- Gate: duplicate-submit convergence test, unauthorized/invalid
  rejection tests, acceptance-only-after-durable-confirmation
  proof, no-receipt-without-backend-evidence rule.

### Phase E — Hardening + acceptance

- Security: CSRF on all state-changing routes, untrusted-data
  escaping audit, fail-closed integrations, no service/Box secrets
  in HTML, request limits.
- Accessibility/resilience: keyboard flow incl. composer + new
  disclosures, focus, mobile widths, loading/empty/stale/error
  states for every new section.
- Browser attempt: probe for a runnable headless browser; if
  available, exercise switching/buckets/composer at desktop and
  mobile widths with screenshots; else disclose exactly (as the
  prompt permits) — never substitute string checks silently.
- Residuals: second-tenant fixture (disposable/local only, never
  prod tenant data); ceremony click-through iff Studio serving is
  owner-feasible (else retained with evidence).
- Full suites + gate self-test + owner-terminal live gate; evidence
  logs; tracker closeout; §8 handoff report.

## Validation plan

- Every behavior ships with a RED→GREEN test; suites:
  `task check`, `task test:live` (UI), affected Studio tests only
  (seed verb if touched, clicontract on route/verb changes).
- Live self-test per phase (disposable PG18 + seeded rows + served
  page + gate run); owner-terminal live gate before closeout.
- Verification matrix (§6) mapped: B0–B5/strip → Phase B+C tests;
  mapping/buckets/evidence → seeded live render; composer rows →
  Phase D gates; sessions/DB → existing + extended gate checks;
  a11y/resilience → manual protocol + disclosure.
- Highest-risk validations: mapping correctness (wrong join leaks
  cross-project data) and intake idempotency (duplicates create
  duplicate work) — both get dedicated adversarial tests.

## Risks / open questions

1. The mapping may not exist as a domain fact (outcome (iii)) —
   the plan treats that as success-with-limits, not failure.
2. The intake contract may collide with the plan2 §9 headless rule
   — flagged for the D-spike; genuine frozen-plan conflicts stop
   for owner direction per AGENTS.md precedence.
3. Shared-checkout collisions on Studio files (peer active) —
   mitigated by protocol + Phase 0 re-verification; sequencing via
   peer message if needed.
4. Browser verification may stay impossible here — disclose, don't
   fake (prompt permits this explicitly).
5. No owner input needed to start Phase 0; P5 gates (migration /
   new Studio surface) will surface as explicit approvals with
   evidence, not open questions.

## Handoff

On completion: §8 report (implementation, reused/new contracts +
why, functionality, exact test commands + results, browser +
security/isolation results, owner-only actions, residuals with
evidence, files changed, baseline-intact confirmation). Tracker
and evidence stay in `miniapp-studio/plans/prompt80/` (P7).
