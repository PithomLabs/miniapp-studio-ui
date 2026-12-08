package ui

import (
	"fmt"
	"time"
)

// GateState is one milestone gate outcome. See
// plans/prompt80/milestone-gates.md for the frozen predicates.
type GateState string

// Milestone gate states.
const (
	GatePassed     GateState = "passed"
	GateBlocked    GateState = "blocked"
	GateIncomplete GateState = "incomplete"
	GateUnverified GateState = "unverified"
)

// MilestoneGate is one B0–B5 strip entry derived from live rows.
type MilestoneGate struct {
	ID      string
	Name    string
	Scope   string
	State   GateState
	Summary string
	At      *time.Time
	Lines   []EvidencePair
}

// DeriveB0 derives the B0 gate: passed ⟺ latest intent approved
// AND latest plan approved; blocked ⟺ a pending (any expiry) or
// denied approval exists; else incomplete.
func DeriveB0(feed ProjectFeed) MilestoneGate {
	g := MilestoneGate{ID: "B0", Name: "Task and conversation management",
		Scope: "Projects, conversations, intent, questions, decisions, approvals, task state"}
	intent, okI := latestIntent(feed.Intents)
	plan, okP := latestPlan(feed.Plans, intent.ID)
	if okI {
		g.Lines = append(g.Lines, EvidencePair{"Intent", intent.ID + " · " + intent.State})
	}
	if okP {
		g.Lines = append(g.Lines, EvidencePair{"Plan", fmt.Sprintf("%s v%d · %s", plan.ID, plan.Version, plan.State)})
	}
	if okI && okP && intent.State == "approved" && plan.State == "approved" {
		g.State = GatePassed
		g.Summary = "intent + plan approved"
		g.At = latestDecision(feed.Approvals, intent.ID, plan.ID, intent.UpdatedAt, plan.UpdatedAt)
		return g
	}
	for _, a := range feed.Approvals {
		if a.State == "pending" || a.State == "denied" {
			g.State = GateBlocked
			g.Summary = fmt.Sprintf("%s %s %s", a.State, a.SubjectType, shortID(a.SubjectID))
			g.Lines = append(g.Lines, EvidencePair{"Approval", a.ID + " · " + a.State})
			if a.DecidedAt != nil {
				g.At = a.DecidedAt
			} else {
				// Pending: waiting since creation (expiry is a
				// deadline, not the deciding instant).
				created := a.CreatedAt
				g.At = &created
			}
			return g
		}
	}
	g.State = GateIncomplete
	g.Summary = "no approved intent + plan yet"
	return g
}

// DeriveB1 derives the B1 gate from the latest validation run by
// (started_at DESC, id DESC): passed/failed decide; anything else
// (or nothing) is incomplete.
func DeriveB1(feed ProjectFeed) MilestoneGate {
	g := MilestoneGate{ID: "B1", Name: "Local development loop",
		Scope: "Local iteration, checkpoints, Git awareness, environment contract, validation"}
	if len(feed.Validations) == 0 {
		g.State = GateIncomplete
		g.Summary = "no validation runs"
		return g
	}
	latest := feed.Validations[0]
	for _, v := range feed.Validations[1:] {
		if v.StartedAt.After(latest.StartedAt) ||
			(v.StartedAt.Equal(latest.StartedAt) && v.ID > latest.ID) {
			latest = v
		}
	}
	g.Lines = append(g.Lines,
		EvidencePair{"Run", latest.ID + " · " + latest.State},
		EvidencePair{"Set", latest.ValidatorSet},
		EvidencePair{"Snapshot", shortDigest(latest.SnapshotDigest)},
	)
	for _, c := range latest.Checks {
		g.Lines = append(g.Lines, EvidencePair{"Check " + c.Name, c.Verdict})
	}
	switch latest.State {
	case "passed":
		g.State = GatePassed
		g.Summary = "latest run " + shortID(latest.ID) + " passed"
		g.At = latest.FinishedAt
	case "failed":
		g.State = GateBlocked
		g.Summary = "latest run " + shortID(latest.ID) + " failed"
		g.At = latest.FinishedAt
	default:
		g.State = GateIncomplete
		g.Summary = "latest run " + shortID(latest.ID) + " " + latest.State
		st := latest.StartedAt
		g.At = &st
	}
	return g
}

// UnverifiedGate builds a no-source milestone entry with its cause.
func UnverifiedGate(id, name, scope, cause string) MilestoneGate {
	return MilestoneGate{ID: id, Name: name, Scope: scope,
		State: GateUnverified, Summary: cause,
		Lines: []EvidencePair{{Label: "Cause", Value: cause}}}
}

// BuildMilestoneGates derives all six strip entries in order.
func BuildMilestoneGates(feed ProjectFeed) []MilestoneGate {
	return []MilestoneGate{
		DeriveB0(feed),
		DeriveB1(feed),
		UnverifiedGate("B2", "Remote Builder Sprite",
			"Resident coding agent, handoff, checkpoint/restore, recovery, connectors",
			"bridge and sprite state is tenant/sprite scoped; no project gate exists"),
		UnverifiedGate("B3", "Application Preview",
			"Per-PR Fly preview plus Neon PR branch; backend planned",
			"deployments are apps-lineage; no project mapping (R5)"),
		UnverifiedGate("B4", "Logs and troubleshooting",
			"Structured logs, failure investigation, diagnostics, recovery",
			"no gate predicate defined for diagnostics"),
		UnverifiedGate("B5", "Staging and production",
			"Persistent staging, protected production, approvals, promotion, rollback",
			"promotions are tenant-scoped; no project gate"),
	}
}

func latestIntent(intents []IntentRow) (IntentRow, bool) {
	if len(intents) == 0 {
		return IntentRow{}, false
	}
	best := intents[0]
	for _, r := range intents[1:] {
		if r.CreatedAt.After(best.CreatedAt) ||
			(r.CreatedAt.Equal(best.CreatedAt) && r.ID > best.ID) {
			best = r
		}
	}
	return best, true
}

func latestPlan(plans []PlanRow, intentID string) (PlanRow, bool) {
	var best PlanRow
	found := false
	for _, p := range plans {
		if p.IntentID != intentID {
			continue
		}
		if !found || p.Version > best.Version ||
			(p.Version == best.Version && p.CreatedAt.After(best.CreatedAt)) {
			best, found = p, true
		}
	}
	return best, found
}

func latestDecision(approvals []ApprovalRow, intentID, planID string, fallbacks ...time.Time) *time.Time {
	var best *time.Time
	consider := func(t *time.Time) {
		if t == nil {
			return
		}
		if best == nil || t.After(*best) {
			out := *t
			best = &out
		}
	}
	for _, a := range approvals {
		if a.State != "approved" && a.State != "denied" {
			continue
		}
		if (a.SubjectType == "intent" && a.SubjectID == intentID) ||
			(a.SubjectType == "plan" && a.SubjectID == planID) {
			consider(a.DecidedAt)
		}
	}
	if best == nil {
		for _, f := range fallbacks {
			consider(&f)
		}
	}
	return best
}
