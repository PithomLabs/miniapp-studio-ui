package ui

import (
	"strings"
	"testing"
	"time"
)

func mustTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestApprovalItemPendingNeedsYou(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	row := ApprovalRow{
		ID: "req-1", ProjectID: "p1", SubjectType: "plan", SubjectID: "plan-9",
		Digest: "sha256:abc", Scopes: []string{"deploy"},
		State: "pending", ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
		CreatedAt: mustTime("2026-12-07T11:00:00Z"), UpdatedAt: mustTime("2026-12-07T11:00:00Z"),
	}
	it := ApprovalItem("tenant-a", "http://127.0.0.1:8080", row, now)
	if it.Bucket != BucketNeedsYou {
		t.Fatalf("bucket = %q, want needs_you", it.Bucket)
	}
	if it.Status != "pending" {
		t.Fatalf("status = %q, want exact stored state", it.Status)
	}
	if !it.OccurredAt.Equal(row.CreatedAt) {
		t.Fatalf("occurred_at overwritten: %v", it.OccurredAt)
	}
	if len(it.Actions) != 1 || !strings.HasSuffix(it.Actions[0].URL, "/v1/approvals/tenant-a/req-1") {
		t.Fatalf("actions = %+v, want single ceremony link", it.Actions)
	}
	if it.Reference.Table != "approval_requests" || it.Reference.ID != "req-1" {
		t.Fatalf("reference = %+v", it.Reference)
	}
}

func TestApprovalItemDecidedDoneKeepsRealState(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	for _, state := range []string{"approved", "denied", "expired"} {
		decided := mustTime("2026-12-07T10:00:00Z")
		row := ApprovalRow{
			ID: "req-" + state, ProjectID: "p1", SubjectType: "intent",
			SubjectID: "i-1", State: state, Approver: "owner:alice",
			DecidedAt: &decided, ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
			CreatedAt: mustTime("2026-12-07T09:00:00Z"), UpdatedAt: decided,
		}
		it := ApprovalItem("tenant-a", "http://127.0.0.1:8080", row, now)
		if it.Bucket != BucketDone {
			t.Fatalf("%s: bucket = %q, want done_today", state, it.Bucket)
		}
		if it.Status != state {
			t.Fatalf("%s: status = %q, want exact state", state, it.Status)
		}
		if it.CompletedAt == nil || !it.CompletedAt.Equal(decided) {
			t.Fatalf("%s: completed_at = %v, want decided_at", state, it.CompletedAt)
		}
		if len(it.Actions) != 0 {
			t.Fatalf("%s: decided item must carry no actions", state)
		}
	}
}

func TestApprovalItemAllSubjectTypesNeedYou(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	// Every approval subject kind — intent, plan, capability, deploy —
	// joins Needs-you with a ceremony link when pending and unexpired.
	for _, subject := range []string{"intent", "plan", "capability", "deploy"} {
		row := ApprovalRow{
			ID: "req-" + subject, ProjectID: "p1", SubjectType: subject,
			SubjectID: "s-1", Digest: "sha256:x", State: "pending",
			ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
			CreatedAt: mustTime("2026-12-07T11:00:00Z"), UpdatedAt: mustTime("2026-12-07T11:00:00Z"),
		}
		it := ApprovalItem("tenant-a", "http://127.0.0.1:8080", row, now)
		if it.Bucket != BucketNeedsYou {
			t.Fatalf("%s: bucket = %q, want needs_you", subject, it.Bucket)
		}
		if len(it.Actions) != 1 || !strings.HasSuffix(it.Actions[0].URL, "/v1/approvals/tenant-a/req-"+subject) {
			t.Fatalf("%s: actions = %+v, want ceremony link", subject, it.Actions)
		}
	}
}

func TestRunningItemsCarryStoredTimestamps(t *testing.T) {
	updated := mustTime("2026-12-07T09:30:00Z")
	intent := IntentItem(IntentRow{ID: "i-1", ProjectID: "p1", Title: "T",
		State: "submitted", CreatedAt: mustTime("2026-12-07T09:00:00Z"), UpdatedAt: updated}, nil)
	if !hasEvidence(intent, "Updated", "2026-12-07 09:30 UTC") {
		t.Fatalf("running intent lacks Updated evidence: %+v", intent.Evidence)
	}
	plan := PlanItem(PlanRow{ID: "pl-1", ProjectID: "p1", IntentID: "i-1",
		Version: 1, State: "proposed", CreatedAt: mustTime("2026-12-07T09:00:00Z"),
		UpdatedAt: updated}, nil)
	if !hasEvidence(plan, "Updated", "2026-12-07 09:30 UTC") {
		t.Fatalf("running plan lacks Updated evidence: %+v", plan.Evidence)
	}
	val := ValidationItem(ValidationRow{ID: "v-1", ProjectID: "p1",
		SnapshotDigest: "sha256:s", State: "running",
		StartedAt: mustTime("2026-12-07T09:00:00Z")})
	if !hasEvidence(val, "Started", "2026-12-07 09:00 UTC") {
		t.Fatalf("running validation lacks Started evidence: %+v", val.Evidence)
	}
	// Done items keep their existing shape: no new timestamp pairs.
	decided := mustTime("2026-12-07T10:00:00Z")
	done := IntentItem(IntentRow{ID: "i-9", ProjectID: "p1", Title: "T",
		State: "approved", CreatedAt: mustTime("2026-12-07T09:00:00Z"),
		UpdatedAt: updated}, &decided)
	if hasEvidence(done, "Updated", "") {
		t.Fatalf("done intent must not gain Updated evidence: %+v", done.Evidence)
	}
}

func TestCeremonyURLPathEscapesIDs(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	row := ApprovalRow{
		ID: "a/b", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-1",
		State: "pending", ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
		CreatedAt: mustTime("2026-12-07T11:00:00Z"), UpdatedAt: mustTime("2026-12-07T11:00:00Z"),
	}
	it := ApprovalItem("ten/ant", "http://127.0.0.1:8080", row, now)
	want := "http://127.0.0.1:8080/v1/approvals/ten%2Fant/a%2Fb"
	if len(it.Actions) != 1 || it.Actions[0].URL != want {
		t.Fatalf("url = %+v, want %q", it.Actions, want)
	}
}

func TestApprovalItemRendersScopes(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	row := ApprovalRow{
		ID: "req-1", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-1",
		Scopes: []string{"deploy", "promote"}, State: "pending",
		ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
		CreatedAt: mustTime("2026-12-07T11:00:00Z"), UpdatedAt: mustTime("2026-12-07T11:00:00Z"),
	}
	it := ApprovalItem("tenant-a", "http://127.0.0.1:8080", row, now)
	if !hasEvidence(it, "Scopes", "deploy") {
		t.Fatalf("scopes missing from evidence: %+v", it.Evidence)
	}
}

func TestApprovalItemLapsedPendingIsDoneNotNeedsYou(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	row := ApprovalRow{
		ID: "req-old", ProjectID: "p1", SubjectType: "plan", SubjectID: "plan-1",
		State: "pending", ExpiresAt: mustTime("2026-12-07T08:00:00Z"),
		CreatedAt: mustTime("2026-12-07T07:00:00Z"), UpdatedAt: mustTime("2026-12-07T07:00:00Z"),
	}
	it := ApprovalItem("tenant-a", "http://127.0.0.1:8080", row, now)
	if it.Bucket != BucketDone {
		t.Fatalf("lapsed pending: bucket = %q, want done_today", it.Bucket)
	}
}

func TestIntentItemSubmittedIsRunning(t *testing.T) {
	row := IntentRow{
		ID: "i-1", ProjectID: "p1", Title: "Build invoicing",
		State: "submitted", CreatedAt: mustTime("2026-12-07T09:00:00Z"),
		UpdatedAt: mustTime("2026-12-07T09:30:00Z"),
	}
	it := IntentItem(row, nil)
	if it.Bucket != BucketRunning || it.Status != "submitted" {
		t.Fatalf("got bucket=%q status=%q", it.Bucket, it.Status)
	}
	if it.Title != "Build invoicing" {
		t.Fatalf("title = %q", it.Title)
	}
}

func TestIntentTerminalStatesAreDone(t *testing.T) {
	decided := mustTime("2026-12-07T10:00:00Z")
	for _, state := range []string{"approved", "superseded"} {
		row := IntentRow{
			ID: "i-1", ProjectID: "p1", Title: "Build it", State: state,
			CreatedAt: mustTime("2026-12-07T09:00:00Z"), UpdatedAt: mustTime("2026-12-07T10:05:00Z"),
		}
		it := IntentItem(row, &decided)
		if it.Bucket != BucketDone || it.Status != state {
			t.Fatalf("%s: got bucket=%q status=%q", state, it.Bucket, it.Status)
		}
		if it.CompletedAt == nil || !it.CompletedAt.Equal(decided) {
			t.Fatalf("%s: completed_at = %v", state, it.CompletedAt)
		}
		unlinked := IntentItem(row, nil)
		if unlinked.Bucket != BucketDone || unlinked.CompletedAt == nil ||
			!unlinked.CompletedAt.Equal(row.UpdatedAt) {
			t.Fatalf("%s unlinked: %+v", state, unlinked)
		}
	}
}

func TestPlanItemDraftAndProposedAreRunning(t *testing.T) {
	for _, state := range []string{"draft", "proposed"} {
		row := PlanRow{
			ID: "pl-1", ProjectID: "p1", IntentID: "i-1", Version: 2,
			Summary: "Two-phase build", State: state,
			CreatedAt: mustTime("2026-12-07T09:00:00Z"), UpdatedAt: mustTime("2026-12-07T09:30:00Z"),
		}
		it := PlanItem(row, nil)
		if it.Bucket != BucketRunning || it.Status != state {
			t.Fatalf("%s: got bucket=%q status=%q", state, it.Bucket, it.Status)
		}
	}
}

func TestPlanItemApprovedUsesLinkedDecisionTime(t *testing.T) {
	decided := mustTime("2026-12-07T10:00:00Z")
	row := PlanRow{
		ID: "pl-1", ProjectID: "p1", IntentID: "i-1", Version: 2,
		State: "approved", CreatedAt: mustTime("2026-12-07T09:00:00Z"),
		UpdatedAt: mustTime("2026-12-07T10:05:00Z"),
	}
	it := PlanItem(row, &decided)
	if it.Bucket != BucketDone || it.Status != "approved" {
		t.Fatalf("got bucket=%q status=%q", it.Bucket, it.Status)
	}
	if it.CompletedAt == nil || !it.CompletedAt.Equal(decided) {
		t.Fatalf("completed_at = %v, want linked decided_at", it.CompletedAt)
	}
	it2 := PlanItem(row, nil)
	if it2.Bucket != BucketDone {
		t.Fatalf("unlinked approved plan bucket = %q, want done", it2.Bucket)
	}
	if it2.CompletedAt == nil || !it2.CompletedAt.Equal(row.UpdatedAt) {
		t.Fatalf("unlinked completed_at = %v, want updated_at fallback", it2.CompletedAt)
	}
	if !hasEvidence(it2, "Completed", "decision time not separately recorded") {
		t.Fatalf("unlinked plan must label the fallback, evidence = %+v", it2.Evidence)
	}
}

func hasEvidence(it StudioItemView, label, substr string) bool {
	for _, e := range it.Evidence {
		if e.Label == label && strings.Contains(e.Value, substr) {
			return true
		}
	}
	return false
}

func TestApprovalDecidedWithoutDecidedAtFallsBackToUpdated(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	updated := mustTime("2026-12-07T10:05:00Z")
	row := ApprovalRow{
		ID: "req-x", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-1",
		State: "approved", UpdatedAt: updated,
		ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
		CreatedAt: mustTime("2026-12-07T09:00:00Z"),
	}
	it := ApprovalItem("tenant-a", "http://127.0.0.1:8080", row, now)
	if it.Bucket != BucketDone {
		t.Fatalf("bucket = %q, want done", it.Bucket)
	}
	if it.CompletedAt == nil || !it.CompletedAt.Equal(updated) {
		t.Fatalf("completed_at = %v, want updated_at (not expiry)", it.CompletedAt)
	}
}

func TestLapsedPendingLabelsTheLapse(t *testing.T) {
	now := mustTime("2026-12-07T12:00:00Z")
	row := ApprovalRow{
		ID: "req-old", ProjectID: "p1", SubjectType: "plan", SubjectID: "plan-1",
		State: "pending", ExpiresAt: mustTime("2026-12-07T08:00:00Z"),
		CreatedAt: mustTime("2026-12-07T07:00:00Z"), UpdatedAt: mustTime("2026-12-07T07:00:00Z"),
	}
	it := ApprovalItem("tenant-a", "http://127.0.0.1:8080", row, now)
	if it.CompletedAt == nil || !it.CompletedAt.Equal(row.ExpiresAt) {
		t.Fatalf("lapsed completed_at = %v, want expiry instant", it.CompletedAt)
	}
	if !hasEvidence(it, "Completed", "lapsed at expiry") {
		t.Fatalf("lapsed item must label the lapse, evidence = %+v", it.Evidence)
	}
}

func TestValidationItemStates(t *testing.T) {
	for _, state := range []string{"queued", "running"} {
		row := ValidationRow{
			ID: "v-1", ProjectID: "p1", SnapshotDigest: "sha256:snap",
			ValidatorSet: "default", State: state,
			StartedAt: mustTime("2026-12-07T09:00:00Z"),
		}
		it := ValidationItem(row)
		if it.Bucket != BucketRunning || it.Status != state {
			t.Fatalf("%s: got bucket=%q status=%q", state, it.Bucket, it.Status)
		}
		if it.OccurredAt.IsZero() {
			t.Fatalf("%s: occurred_at must be started_at", state)
		}
	}
	for _, state := range []string{"passed", "failed"} {
		fin := mustTime("2026-12-07T10:00:00Z")
		checks := []ValidationCheck{{Name: "admit", Verdict: "pass"}}
		if state == "failed" {
			checks = []ValidationCheck{{Name: "admit", Verdict: "fail"}}
		}
		row := ValidationRow{
			ID: "v-" + state, ProjectID: "p1", SnapshotDigest: "sha256:snap",
			State: state, StartedAt: mustTime("2026-12-07T09:00:00Z"),
			FinishedAt: &fin, Checks: checks,
		}
		it := ValidationItem(row)
		if it.Bucket != BucketDone || it.Status != state {
			t.Fatalf("%s: got bucket=%q status=%q", state, it.Bucket, it.Status)
		}
		if it.CompletedAt == nil || !it.CompletedAt.Equal(fin) {
			t.Fatalf("%s: completed_at = %v", state, it.CompletedAt)
		}
	}
}

func TestSameUTCDayBoundary(t *testing.T) {
	a := mustTime("2026-12-07T00:00:00Z")
	b := mustTime("2026-12-07T23:59:59Z")
	c := mustTime("2026-12-06T23:59:59Z")
	if !SameUTCDay(a, b) {
		t.Fatal("same UTC day must match")
	}
	if SameUTCDay(a, c) {
		t.Fatal("adjacent UTC days must not match")
	}
}
