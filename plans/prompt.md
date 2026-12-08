Give the coding agent the following prompt. It explicitly authorizes autonomous implementation through final delivery—not another planning or partial implementation exercise.

# Miniapp Studio — Complete Roadmap A Developer Workspace

**Mission: Finish and deliver the complete, production-functional Miniapp Studio Developer Workspace. Do not stop at the next slice, another implementation plan, or another read-only milestone.**

You are the autonomous senior engineer responsible for completing Roadmap A (B0–B5) in:

`/home/chaschel/Documents/go/miniapp-studio-ui`

The user authorizes you to investigate, design, implement, integrate, test, fix, and verify everything necessary to deliver the final UI described below. Make reasonable architectural decisions independently. Do not request clarification or wait for approval for ordinary implementation decisions.

## 1. Current verified baseline

The following work is complete and accepted. Preserve it.

- Independent Go module: `github.com/PithomLabs/miniapp-studio-ui`.
- Server-rendered Go using `html/template`; zero JavaScript.
- One project workspace page with B0–B5 milestone strip.
- Three activity buckets: Needs you, Running quietly, Done today.
- Expandable inline evidence.
- Project-specific routes and project selector.
- Authenticated sessions, Studio PostgreSQL integration, RLS and project scoping.
- Read-only database transactions enforced by PostgreSQL itself.
- Instruction composer currently disabled because no browser intake contract was available.
- The B0–B5 strip currently uses the dated 2026-11-27 baseline snapshot.
- Activity data currently covers SOS-lineage rows; apps-lineage records are excluded pending an authoritative apps↔projects mapping.
- Needs-you approvals deep-link to Studio's authoritative approval ceremony. The UI does not complete approvals.
- `/` redirects to the newest authorized project.
- Existing Taskfile workflows and integration contracts are established.

Milestone 2 was accepted against `studio_dev_ui`. The verified seed counts were needs=1, running=4, done=2 across two projects. All eight checks passed, and read-only enforcement was verified with a complete 405 matrix and unchanged row counts.

All ten deferred review minors have since been closed RED→GREEN. `task check` and `task test:live` passed across all five packages. See:

`plans/prompt80/evidence/minors-v1.log`

Other evidence:

- `plans/prompt80/evidence/gate2-smoke-v1.log`
- `plans/prompt80/evidence/gate4-v1.log`
- `plans/prompt80/todo.md`

Two integration residuals remain honestly disclosed:

1. Cross-tenant verification against a second real tenant.
2. Live approval-ceremony click-through when Studio is serving.

Do not regress any accepted milestone or reopen completed work without evidence of a structural defect.

## 2. Final product objective

Deliver one complete, responsive, minimal Developer Workspace per authorized Studio project.

The finished page must let a developer:

1. Understand the project's actual B0–B5 progress.
2. See what requires human attention.
3. Understand what is actively running and whether it is healthy.
4. Inspect completed work and its evidence.
5. Follow authoritative approval ceremonies.
6. Submit a new project instruction through the real Studio prompt-intake workflow.
7. Switch between authorized projects without seeing stale or unauthorized data.

The UI is a thin presentation and interaction layer over Studio's authoritative state, authorization and orchestration.

It must not become another workflow engine.

**Roadmap B (R0–R8) is explicitly out of scope.** Keep the Developer Workspace and Automation Operations Studio as separate experiences.

## 3. Required work — complete all areas

### A. Live B0–B5 milestone integration

Replace the dated November 27 baseline snapshot with live, authoritative milestone/gate evidence.

Investigate the canonical milestone definitions, gate records, evidence sources and lifecycle semantics in the existing Studio repositories.

Requirements:

- All six milestones always remain visible.
- Use canonical names and definitions.
- Display actual status, evidence, timestamps, blockers and next steps where available.
- Distinguish not started, in progress, blocked, complete and unknown/unavailable.
- A milestone is complete only when its authoritative gate/evidence source confirms completion.
- Selecting a milestone should reveal useful details inline.
- Evidence must link to its actual source where permissions allow.
- Never infer completion from an activity item, test result, agent assertion or stale snapshot.

If the necessary read contract is missing, trace the source of truth and implement the smallest appropriate authoritative read contract at the owning Studio boundary. Do not create a UI-owned duplicate of milestone state.

The dated snapshot may remain as explicitly labeled historical information, but must no longer masquerade as live progress.

### B. Complete project and application mapping

Resolve the existing SOS-lineage versus apps-lineage limitation.

Discover the canonical relationship among:

- Studio projects;
- Studio apps;
- application build/deployment records;
- associated work units, plans and evidence.

Implement an authoritative apps↔projects mapping.

Requirements:

- Include relevant apps-lineage records in the correct project workspace.
- Preserve tenant boundaries.
- Do not infer relationships from project names, slugs or coincidentally matching IDs.
- Do not leak records belonging to another project or tenant.
- Switching projects must refresh every relevant section consistently.
- Reject unauthorized or unknown project identifiers server-side.

Prefer existing canonical foreign keys and relationships. Introduce a new persistent relationship only when the underlying domain actually needs one, and place ownership, constraints and migrations in the appropriate Studio layer—not in a UI-specific shadow database.

### C. Complete the three activity buckets

Retain the established visual language and reusable item presentation.

**Needs you**

Show genuine human attention requirements, including relevant build/plan approvals.

Display concise context, evidence and the appropriate next action.

Preserve the established ruling: approvals remain authoritative Studio ceremonies. Do not implement a competing approval system inside the UI. Deep-links must preserve project and tenant context.

**Running quietly**

Display real active work, meaningful status and last-updated/heartbeat information.

Distinguish healthy, blocked, failed, stale and unknown conditions. Never infer health from display text or simply from an active lifecycle state.

Resolve terminal intent rows correctly. Approved or superseded intents must be reconciled through their linked approval decisions rather than remaining indefinitely in Running.

**Done today**

Show genuine completed work with completion time and evidence/receipt references.

Use the configured project/user timezone and calendar-day boundary, not a rolling 24-hour window.

Keep created, updated and completed timestamps distinct.

Never represent deferred, canceled or failed work as successful completion. Preserve accurate terminal-state semantics.

**Item details**

Keep technical evidence inline: source references, work-unit IDs, hashes, approval references, receipt IDs, commits, PRs and deployment IDs as appropriate.

Reuse existing Studio records and identifiers. Do not create a universal database table just to make the UI easier to render.

### D. Enable the instruction composer end-to-end

This is a required final functionality, not an optional visual enhancement.

The current disabled composer must become a functional project-scoped instruction submission mechanism.

Investigate and reuse the existing Studio prompt-intake workflow and Box-driven control-plane architecture.

Requirements:

1. Accept a project-scoped natural-language instruction.
2. Authenticate the operator and authorize access to the selected project.
3. Submit through a real server-side intake contract.
4. Preserve the project's canonical identity and tenant context.
5. Use the established Box prompt-folder/intake path where that is the current orchestration contract.
6. Make submission durable and idempotent.
7. Prevent overwrites and duplicate processing.
8. Return a genuine server-confirmed acceptance reference.
9. Display the actual intake status and reference.
10. Allow the normal Studio orchestration to process the instruction.

The composer must not:

- execute agents directly;
- create a separate orchestration loop;
- simulate conversational responses;
- use regex intent matching;
- fabricate successful submissions;
- bypass the human approval and policy model;
- write directly to Studio PostgreSQL using the UI's read-only database credentials.

Use a conventional server-rendered POST/form flow compatible with the zero-JavaScript architecture.

If an existing intake endpoint is missing, investigate whether a minimal Studio-owned integration contract is required. Implement the smallest safe contract within the existing architecture. Keep orchestration and Box ownership in Studio rather than duplicating them in the UI module.

The composer may only report acceptance after the backend confirms durable intake.

### E. Finish project workspace behavior

The finished page should retain:

- Studio brand/header.
- Authorized project selector.
- Accurate compact project status.
- B0–B5 strip.
- Needs you.
- Running quietly.
- Done today.
- Inline expandable evidence.
- Functional instruction composer.

Support meaningful loading, empty, unavailable, stale and error states.

Keep the layout narrow, responsive and readable.

Preserve the visual direction of `Studio.html` and `prompt(1).md`: warm neutral background, restrained surfaces, simple typography, compact borders and forest-green accent.

Do not introduce:

- a JavaScript framework;
- a client-side router;
- a state-management library;
- a new design system;
- a full chat interface;
- a fake activity ledger;
- a developer-mode toggle;
- business-specific dashboard metrics;
- global pause/resume controls without a separately established safety contract.

Maintain zero JavaScript unless an unavoidable, documented browser requirement is proven. Prefer server-rendered HTML and normal HTTP interactions.

## 4. Architecture and security invariants

These are non-negotiable.

- Preserve the independent `miniapp-studio-ui` module boundary.
- Reuse existing Go, template, authentication, project, database and Taskfile conventions.
- Keep Studio as the authoritative platform.
- Maintain server-side tenant and project authorization on every relevant request.
- Preserve forced RLS and the existing session-hash integration contract.
- Preserve the PostgreSQL-enforced read-only guarantee for UI database transactions.
- Do not weaken isolation to simplify project or app mapping.
- Do not expose service credentials or Box tokens to HTML.
- Validate and escape all untrusted data.
- Protect state-changing HTTP requests against CSRF.
- Enforce appropriate request size and validation limits.
- Ensure idempotency and explicit error handling for instruction submission.
- Never show success before a durable backend result.
- Never show stale data under a different project heading.
- Keep all external integrations fail-closed when credentials or authorization are missing.

Any required Studio-side modifications must respect existing ownership boundaries and must be limited to the smallest necessary contracts.

## 5. Autonomous execution protocol

You are authorized to execute the implementation, not merely propose it.

Work in this order:

**Step 1 — Reconnaissance**

Inspect the existing repositories, `AGENTS.md`, Taskfiles, contracts, schemas, routes, tests, evidence and peer-agent activity.

Recover the precise current implementation state before editing.

**Step 2 — Establish work ownership**

The shared checkout has other active peer sessions.

Use the already-selected shared-worktree coordination protocol:

- Message the other agent where necessary.
- Establish explicit file ownership.
- Avoid editing files currently owned by another agent.
- Use strict hunk discipline.
- Reinspect diffs before every multi-file operation.
- Re-run affected tests after shared edits.

Do not create a branch, worktree or commit. The existing `AGENTS.md` §7 and owner's shared-checkout ruling take precedence.

Do not overwrite, revert, reset or stash peer work.

**Step 3 — Implement the complete system**

Execute the required work in dependency order:

1. Live B0–B5 authoritative gate integration.
2. Canonical apps↔projects mapping.
3. Complete item aggregation and lifecycle semantics.
4. Real instruction-intake integration.
5. Final responsive UI and server-rendered interactions.
6. Security, accessibility and resilience hardening.

Do not stop at a design document or an intermediate working prototype.

Do not ask the owner to choose between implementation approaches. Investigate the architecture and select the smallest correct solution.

**Step 4 — Verify continuously**

After each coherent implementation unit, run focused tests and inspect the shared diff.

Fix root causes, not just symptoms.

Add deterministic regression tests for the invariants affected.

**Step 5 — Perform final acceptance**

Use existing Taskfile commands and existing environment contracts.

Run the complete available verification suite, including live integration tests.

Do not claim a test passed unless it actually ran.

## 6. Required verification matrix

The final implementation must prove:

| Area                 | Acceptance                                                    |
| -------------------- | ------------------------------------------------------------- |
| B0–B5                | Six milestones always render with authoritative live status   |
| Milestone evidence   | Actual evidence and blockers are accessible                   |
| Project selector     | Only authorized projects are listed                           |
| App mapping          | Correct apps-lineage and SOS-lineage records appear           |
| Tenant isolation     | Cross-tenant access is rejected                               |
| Project isolation    | No cross-project records or stale-data flashes                |
| Needs you            | Only genuine human-attention items appear                     |
| Running              | Accurate active, stale, blocked and failed states             |
| Done today           | Correct completion semantics and timezone boundaries          |
| Terminal intents     | Linked approval state prevents eternally-running rows         |
| Evidence             | Inline references resolve correctly and securely              |
| Ceremony             | Approval links resolve to the authoritative Studio ceremony   |
| Composer             | Real durable project-scoped intake succeeds                   |
| Composer idempotency | Duplicate submission cannot create duplicate work             |
| Composer security    | Unauthorized submissions and invalid input are rejected       |
| Database             | UI transaction writes remain prohibited                       |
| Sessions             | Existing session and cookie security contracts are preserved  |
| Accessibility        | Keyboard navigation, focus, semantics and responsive behavior |
| Resilience           | Loading, empty, stale, unavailable and error states work      |
| Regression           | Previously accepted milestones remain green                   |

### Browser verification

The previous work did not include a live browser render or screenshot.

Close this gap if the available environment permits.

Inspect the actual rendered page at desktop and mobile widths. Exercise project switching, milestone evidence, activity disclosure, ceremony navigation and composer submission.

Verify that the actual browser behavior matches the server-side contract.

Do not substitute HTML string checks for real browser verification when a browser is available. Do not add a heavyweight browser dependency solely for cosmetic testing if the environment cannot support it; disclose the exact limitation.

### Existing residuals

Try to resolve the two existing integration residuals autonomously:

- Use a disposable, isolated second-tenant fixture to prove cross-tenant behavior where possible. Never mutate production tenant data merely to manufacture a test.
- Start Studio through its established `task dev:serve` workflow where the environment permits, then verify live ceremony reachability.

If credentials, owner provisioning or an external service make a live test impossible, retain the exact residual with evidence. Do not fabricate a pass.

## 7. Definition of done

The assignment is complete only when:

1. The final Developer Workspace represents all B0–B5 milestones using live authoritative evidence.
2. Both relevant apps-lineage and SOS-lineage data are correctly mapped to authorized projects.
3. All three activity buckets accurately represent real Studio lifecycle states.
4. Evidence is inspectable inline.
5. Approval ceremonies remain owned by Studio.
6. The instruction composer submits real durable requests through the actual Studio intake path.
7. Project and tenant isolation remain intact.
8. The UI remains minimal, responsive and server-rendered.
9. All existing and newly added verification gates pass.
10. The previous accepted milestones and evidence remain intact.
11. The final tracker accurately reflects completed work and unavoidable external dependencies.

No fake data, hardcoded production status, simulated chat, placeholder success or hidden unfinished feature is acceptable.

## 8. Final handoff

Update the repository tracker and create a complete evidence record under an appropriately named `plans/promptXX/` directory.

Report:

- What was implemented.
- Which existing contracts were reused.
- Any new contracts or migrations and why they were necessary.
- The final UI functionality.
- Exact test commands and results.
- Browser verification results and screenshots, if available.
- Security and isolation verification.
- Any genuinely unavoidable owner-only actions.
- Remaining residuals, with evidence.
- Exact files changed.
- Confirmation that peer work and the accepted baseline remain intact.

Do not commit or create branches/worktrees.

Do not initiate another general review cycle. Fix structural blockers and demonstrated defects; do not reopen accepted work over stylistic preferences or non-blocking review suggestions.

---

**Final instruction:** The goal is a finished, functional Roadmap A Developer Workspace—not another milestone that merely makes the next milestone possible. Exercise autonomous engineering judgment within these boundaries and deliver the complete result in the current working session.

## **What this prompt changes**

It explicitly closes the three gaps that would otherwise leave the UI perpetually incomplete:

- **Live B0–B5 evidence**, rather than the dated snapshot.
- **Apps↔projects mapping**, rather than permanently excluding apps-lineage data.
- **Real instruction intake**, rather than leaving the composer disabled.

It also preserves the accepted zero-JavaScript Go architecture, Studio-owned approval ceremonies, PostgreSQL read-only enforcement and shared-checkout coordination.

The key instruction is to finish the entire Roadmap A experience, not to return with another plan or ask you to choose the next slice.