package ui

import (
	"strings"
	"testing"
	"time"
)

func TestB0EmptyIsIncomplete(t *testing.T) {
	g := DeriveB0(ProjectFeed{})
	if g.State != GateIncomplete {
		t.Fatalf("state = %q, want incomplete", g.State)
	}
}

func TestB0ProgressWithoutApprovalsIsIncomplete(t *testing.T) {
	feed := ProjectFeed{
		Intents: []IntentRow{{ID: "i-1", ProjectID: "p1", State: "submitted"}},
		Plans:   []PlanRow{{ID: "pl-1", ProjectID: "p1", IntentID: "i-1", Version: 1, State: "proposed"}},
	}
	if g := DeriveB0(feed); g.State != GateIncomplete {
		t.Fatalf("state = %q, want incomplete", g.State)
	}
}

func TestB0PendingIsBlockedEvenWhenLapsed(t *testing.T) {
	for _, exp := range []string{"2026-12-07T12:15:00Z", "2026-12-06T08:00:00Z"} {
		feed := ProjectFeed{
			Intents: []IntentRow{{ID: "i-1", ProjectID: "p1", State: "submitted"}},
			Plans:   []PlanRow{{ID: "pl-1", ProjectID: "p1", IntentID: "i-1", Version: 1, State: "proposed"}},
			Approvals: []ApprovalRow{{
				ID: "a-1", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-1",
				State: "pending", ExpiresAt: mustTime(exp),
			}},
		}
		if g := DeriveB0(feed); g.State != GateBlocked {
			t.Fatalf("expiry %s: state = %q, want blocked", exp, g.State)
		}
	}
}

func TestB0DeniedIsBlocked(t *testing.T) {
	decided := mustTime("2026-12-07T10:00:00Z")
	feed := ProjectFeed{
		Intents: []IntentRow{{ID: "i-1", ProjectID: "p1", State: "submitted"}},
		Plans:   []PlanRow{{ID: "pl-1", ProjectID: "p1", IntentID: "i-1", Version: 1, State: "proposed"}},
		Approvals: []ApprovalRow{{
			ID: "a-1", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-1",
			State: "denied", DecidedAt: &decided,
			ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
		}},
	}
	if g := DeriveB0(feed); g.State != GateBlocked {
		t.Fatalf("state = %q, want blocked", g.State)
	}
}

func TestB0ApprovedPairIsPassed(t *testing.T) {
	di := mustTime("2026-12-07T09:00:00Z")
	dp := mustTime("2026-12-07T10:00:00Z")
	feed := ProjectFeed{
		Intents: []IntentRow{{ID: "i-1", ProjectID: "p1", State: "approved"}},
		Plans:   []PlanRow{{ID: "pl-1", ProjectID: "p1", IntentID: "i-1", Version: 2, State: "approved"}},
		Approvals: []ApprovalRow{
			{ID: "a-i", ProjectID: "p1", SubjectType: "intent", SubjectID: "i-1", State: "approved", DecidedAt: &di, ExpiresAt: di},
			{ID: "a-p", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-1", State: "approved", DecidedAt: &dp, ExpiresAt: dp},
		},
	}
	g := DeriveB0(feed)
	if g.State != GatePassed {
		t.Fatalf("state = %q, want passed", g.State)
	}
	if g.At == nil || !g.At.Equal(dp) {
		t.Fatalf("at = %v, want latest decision %v", g.At, dp)
	}
	// A denied earlier request does not override the pass.
	feed.Approvals = append(feed.Approvals, ApprovalRow{
		ID: "a-old", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-1",
		State: "denied", DecidedAt: &di, ExpiresAt: di,
	})
	if g := DeriveB0(feed); g.State != GatePassed {
		t.Fatalf("denied-then-approved: state = %q, want passed", g.State)
	}
}

func TestB1States(t *testing.T) {
	if g := DeriveB1(ProjectFeed{}); g.State != GateIncomplete {
		t.Fatalf("empty: %q", g.State)
	}
	for _, tc := range []struct {
		state string
		want  GateState
	}{
		{"queued", GateIncomplete}, {"running", GateIncomplete},
		{"passed", GatePassed}, {"failed", GateBlocked},
	} {
		fin := mustTime("2026-12-07T10:00:00Z")
		row := ValidationRow{ID: "v-1", ProjectID: "p1", State: tc.state,
			StartedAt: mustTime("2026-12-07T09:00:00Z")}
		if tc.state == "passed" || tc.state == "failed" {
			row.FinishedAt = &fin
		}
		g := DeriveB1(ProjectFeed{Validations: []ValidationRow{row}})
		if g.State != tc.want {
			t.Fatalf("%s: state = %q, want %q", tc.state, g.State, tc.want)
		}
		if (tc.want == GatePassed || tc.want == GateBlocked) &&
			(g.At == nil || !g.At.Equal(fin)) {
			t.Fatalf("%s: at = %v, want finished_at", tc.state, g.At)
		}
	}
}

func TestB1LatestWinsWithTiebreak(t *testing.T) {
	at := mustTime("2026-12-07T09:00:00Z")
	fin := mustTime("2026-12-07T10:00:00Z")
	feed := ProjectFeed{Validations: []ValidationRow{
		{ID: "v-a", ProjectID: "p1", State: "failed", StartedAt: at, FinishedAt: &fin},
		{ID: "v-b", ProjectID: "p1", State: "passed", StartedAt: at, FinishedAt: &fin},
	}}
	g := DeriveB1(feed)
	if g.State != GatePassed {
		t.Fatalf("tie: state = %q, want passed (id DESC wins)", g.State)
	}
	if !strings.Contains(g.Summary, "v-b") {
		t.Fatalf("tie: summary %q must name v-b", g.Summary)
	}
}

func TestGatesB2ThroughB5Unverified(t *testing.T) {
	gates := BuildMilestoneGates(ProjectFeed{})
	if len(gates) != 6 {
		t.Fatalf("gates = %d, want 6", len(gates))
	}
	for _, id := range []string{"B2", "B3", "B4", "B5"} {
		var found *MilestoneGate
		for i := range gates {
			if gates[i].ID == id {
				found = &gates[i]
			}
		}
		if found == nil {
			t.Fatalf("%s missing", id)
		}
		if found.State != GateUnverified {
			t.Fatalf("%s: state = %q, want unverified", id, found.State)
		}
		if found.Summary == "" {
			t.Fatalf("%s: cause missing", id)
		}
	}
}

var _ = time.Now
