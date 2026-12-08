package ui

import (
	"context"
	"testing"
)

type fakeReader struct {
	session  Session
	sessErr  error
	projects []Project
	projErr  error
	feed     ProjectFeed
	feedErr  error
}

func (f *fakeReader) LookupSession(_ context.Context, _ string) (Session, error) {
	return f.session, f.sessErr
}

func (f *fakeReader) ListProjects(_ context.Context, _ string) ([]Project, error) {
	return f.projects, f.projErr
}

func (f *fakeReader) LoadFeed(_ context.Context, _, _ string) (ProjectFeed, error) {
	return f.feed, f.feedErr
}

func TestLookupSessionPropagatesNoSession(t *testing.T) {
	r := &fakeReader{sessErr: ErrNoSession}
	_, err := r.LookupSession(context.Background(), "bogus")
	if err != ErrNoSession {
		t.Fatalf("err = %v, want ErrNoSession", err)
	}
}

func TestAssemblePageBucketsAndDayFilter(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	decidedToday := mustTime("2026-12-07T10:00:00Z")
	decidedOld := mustTime("2026-12-06T10:00:00Z")
	fin := mustTime("2026-12-07T09:00:00Z")
	feed := ProjectFeed{
		Approvals: []ApprovalRow{
			{ID: "a-need", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-1",
				State: "pending", ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
				CreatedAt: mustTime("2026-12-07T11:00:00Z"), UpdatedAt: mustTime("2026-12-07T11:00:00Z")},
			{ID: "a-done", ProjectID: "p1", SubjectType: "intent", SubjectID: "i-1",
				State: "approved", Approver: "owner:a", DecidedAt: &decidedToday,
				ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
				CreatedAt: mustTime("2026-12-07T09:00:00Z"), UpdatedAt: decidedToday},
			{ID: "a-old", ProjectID: "p1", SubjectType: "intent", SubjectID: "i-2",
				State: "denied", DecidedAt: &decidedOld,
				ExpiresAt: mustTime("2026-12-06T12:15:00Z"),
				CreatedAt: mustTime("2026-12-06T09:00:00Z"), UpdatedAt: decidedOld},
		},
		Plans: []PlanRow{
			{ID: "pl-1", ProjectID: "p1", IntentID: "i-1", Version: 1,
				State: "proposed", CreatedAt: mustTime("2026-12-07T09:00:00Z"),
				UpdatedAt: mustTime("2026-12-07T09:30:00Z")},
		},
		Validations: []ValidationRow{
			{ID: "v-1", ProjectID: "p1", SnapshotDigest: "sha256:s", State: "passed",
				StartedAt: mustTime("2026-12-07T08:00:00Z"), FinishedAt: &fin},
		},
	}
	page := AssemblePage("tenant-a", "http://127.0.0.1:8080", "p1", feed, now)
	if len(page.NeedsYou) != 1 || page.NeedsYou[0].ID != "approval:a-need" {
		t.Fatalf("needs_you = %+v", page.NeedsYou)
	}
	if len(page.Running) != 1 || page.Running[0].ID != "plan:pl-1" {
		t.Fatalf("running = %+v", page.Running)
	}
	if len(page.Done) != 2 {
		t.Fatalf("done has %d items, want 2 (today only)", len(page.Done))
	}
	for _, it := range page.Done {
		if it.ID == "approval:a-old" {
			t.Fatal("yesterday's decision leaked into done_today")
		}
	}
}

func TestAssemblePageLinksPlanToItsApprovalDecision(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	decided := mustTime("2026-12-07T10:00:00Z")
	feed := ProjectFeed{
		Approvals: []ApprovalRow{
			{ID: "a-1", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-7",
				State: "approved", DecidedAt: &decided,
				ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
				CreatedAt: mustTime("2026-12-07T09:00:00Z"), UpdatedAt: decided},
		},
		Plans: []PlanRow{
			{ID: "pl-7", ProjectID: "p1", IntentID: "i-1", Version: 3,
				State: "approved", CreatedAt: mustTime("2026-12-07T09:00:00Z"),
				UpdatedAt: mustTime("2026-12-07T10:05:00Z")},
		},
	}
	page := AssemblePage("tenant-a", "http://127.0.0.1:8080", "p1", feed, now)
	var found *StudioItemView
	for i := range page.Done {
		if page.Done[i].ID == "plan:pl-7" {
			found = &page.Done[i]
		}
	}
	if found == nil {
		t.Fatal("approved plan missing from done")
	}
	if found.CompletedAt == nil || !found.CompletedAt.Equal(decided) {
		t.Fatalf("plan completed_at = %v, want linked decided_at", found.CompletedAt)
	}
}

func TestAssemblePageLinksIntentToItsApprovalDecision(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	decided := mustTime("2026-12-07T10:00:00Z")
	feed := ProjectFeed{
		Approvals: []ApprovalRow{
			{ID: "a-1", ProjectID: "p1", SubjectType: "intent", SubjectID: "i-7",
				State: "approved", DecidedAt: &decided,
				ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
				CreatedAt: mustTime("2026-12-07T09:00:00Z"), UpdatedAt: decided},
		},
		Intents: []IntentRow{
			{ID: "i-7", ProjectID: "p1", Title: "Linked", State: "approved",
				CreatedAt: mustTime("2026-12-07T09:00:00Z"),
				UpdatedAt: mustTime("2026-12-07T10:05:00Z")},
		},
	}
	page := AssemblePage("tenant-a", "http://127.0.0.1:8080", "p1", feed, now)
	var found *StudioItemView
	for i := range page.Done {
		if page.Done[i].ID == "intent:i-7" {
			found = &page.Done[i]
		}
	}
	if found == nil {
		t.Fatal("approved intent missing from done (terminal intents must reconcile, never linger in running)")
	}
	if found.CompletedAt == nil || !found.CompletedAt.Equal(decided) {
		t.Fatalf("intent completed_at = %v, want linked decided_at", found.CompletedAt)
	}
	for _, it := range page.Running {
		if it.ID == "intent:i-7" {
			t.Fatal("approved intent lingers in running")
		}
	}
}

func TestPlanLinksNewestDecision(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	oldDecided := mustTime("2026-12-06T10:00:00Z")
	newDecided := mustTime("2026-12-07T10:00:00Z")
	feed := ProjectFeed{
		Approvals: []ApprovalRow{
			{ID: "a-new", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-7",
				State: "approved", DecidedAt: &newDecided,
				ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
				CreatedAt: mustTime("2026-12-07T09:00:00Z"), UpdatedAt: newDecided},
			{ID: "a-old", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-7",
				State: "denied", DecidedAt: &oldDecided,
				ExpiresAt: mustTime("2026-12-06T12:15:00Z"),
				CreatedAt: mustTime("2026-12-06T09:00:00Z"), UpdatedAt: oldDecided},
		},
		Plans: []PlanRow{
			{ID: "pl-7", ProjectID: "p1", IntentID: "i-1", Version: 3,
				State: "approved", CreatedAt: mustTime("2026-12-07T09:00:00Z"),
				UpdatedAt: mustTime("2026-12-07T10:05:00Z")},
		},
	}
	page := AssemblePage("tenant-a", "http://127.0.0.1:8080", "p1", feed, now)
	var found *StudioItemView
	for i := range page.Done {
		if page.Done[i].ID == "plan:pl-7" {
			found = &page.Done[i]
		}
	}
	if found == nil {
		t.Fatal("approved plan missing from done")
	}
	if found.CompletedAt == nil || !found.CompletedAt.Equal(newDecided) {
		t.Fatalf("plan completed_at = %v, want newest decision %v", found.CompletedAt, newDecided)
	}
}

func TestHashSessionTokenMatchesStudioContract(t *testing.T) {
	// Contract: hex(sha256(token)), mirroring Studio store.HashToken
	// (store/sessions.go) so UI cookies validate via session_lookup.
	got := HashSessionToken("test-token")
	want := "4c5dc9b7708905f77f5e5d16316b5dfb425e68cb326dcd55a860e90a7707031e"
	if got != want {
		t.Fatalf("hash = %s, want %s", got, want)
	}
}
