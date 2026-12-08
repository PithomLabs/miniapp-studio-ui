// Package ui is the Studio Developer Workspace: a server-rendered,
// read-only project page over existing Studio records.
package ui

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Bucket states. Buckets are queries over stored lifecycle state,
// never stored separately.
const (
	BucketNeedsYou = "needs_you"
	BucketRunning  = "running"
	BucketDone     = "done_today"
)

// StudioItemView is the domain-neutral presentation of one Studio
// record. It is a read adapter: no new table backs it.
type StudioItemView struct {
	ID          string
	ProjectID   string
	Kind        string
	Bucket      string
	Status      string
	Title       string
	Summary     string
	OccurredAt  time.Time
	UpdatedAt   time.Time
	CompletedAt *time.Time
	Actions     []ItemAction
	Evidence    []EvidencePair
	Reference   SourceRef
}

// ItemAction is one server-authorized action. In v1 every action is
// an external ceremony link; no POST actions exist.
type ItemAction struct {
	Label string
	URL   string
}

// EvidencePair is one provenance fact, rendered escaped.
type EvidencePair struct {
	Label string
	Value string
}

// SourceRef names the stored row behind the item.
type SourceRef struct {
	Table string
	ID    string
}

// ApprovalRow mirrors studio.approval_requests columns the page reads.
type ApprovalRow struct {
	ID          string
	ProjectID   string
	SubjectType string
	SubjectID   string
	Digest      string
	Scopes      []string
	State       string
	Approver    string
	DecidedAt   *time.Time
	ExpiresAt   time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ApprovalItem maps one approval request. Pending and unexpired is
// Needs you; decided — or lapsed past expiry — is Done with the
// exact stored state preserved.
func ApprovalItem(tenant, ceremonyBase string, a ApprovalRow, now time.Time) StudioItemView {
	it := StudioItemView{
		ID: "approval:" + a.ID, ProjectID: a.ProjectID, Kind: "approval",
		Status: a.State, OccurredAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
		Reference: SourceRef{Table: "approval_requests", ID: a.ID},
	}
	it.Title = fmt.Sprintf("Review %s %s", a.SubjectType, shortID(a.SubjectID))
	it.Summary = fmt.Sprintf("digest %s", shortDigest(a.Digest))
	it.Evidence = []EvidencePair{
		{Label: "Subject", Value: a.SubjectType + ":" + a.SubjectID},
		{Label: "Digest", Value: a.Digest},
	}
	if len(a.Scopes) > 0 {
		it.Evidence = append(it.Evidence, EvidencePair{Label: "Scopes", Value: strings.Join(a.Scopes, ", ")})
	}
	if a.Approver != "" {
		it.Evidence = append(it.Evidence, EvidencePair{Label: "Decided by", Value: a.Approver})
	}
	switch {
	case a.State == "pending" && now.Before(a.ExpiresAt):
		it.Bucket = BucketNeedsYou
		it.Actions = []ItemAction{{
			Label: "Open ceremony",
			URL: fmt.Sprintf("%s/v1/approvals/%s/%s",
				ceremonyBase, url.PathEscape(tenant), url.PathEscape(a.ID)),
		}}
	case a.DecidedAt != nil:
		it.Bucket = BucketDone
		it.CompletedAt = a.DecidedAt
	case a.State == "pending":
		// Lapsed past expiry with no decision: Done by the expiry
		// instant — the moment it lapsed — labeled as such.
		it.Bucket = BucketDone
		exp := a.ExpiresAt
		it.CompletedAt = &exp
		it.Evidence = append(it.Evidence, EvidencePair{
			Label: "Completed", Value: "lapsed at expiry — no decision recorded",
		})
	default:
		// Decided rows without decided_at: Done by last update,
		// labeled — expiry is not a decision instant.
		it.Bucket = BucketDone
		upd := a.UpdatedAt
		it.CompletedAt = &upd
		it.Evidence = append(it.Evidence, EvidencePair{
			Label: "Completed", Value: "last update — decision time not separately recorded",
		})
	}
	return it
}

// IntentRow mirrors the studio.intents columns the page reads.
type IntentRow struct {
	ID        string
	ProjectID string
	Title     string
	State     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// IntentItem maps one intent. Submitted intents are pipeline work
// in progress: Running. Approved/superseded intents are Done,
// dated by the linked approval decision when known, else by last
// update with the fallback labeled (same rule as plans).
func IntentItem(r IntentRow, decidedAt *time.Time) StudioItemView {
	it := StudioItemView{
		ID: "intent:" + r.ID, ProjectID: r.ProjectID, Kind: "intent",
		Status: r.State, Title: r.Title,
		OccurredAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		Reference: SourceRef{Table: "intents", ID: r.ID},
	}
	switch r.State {
	case "approved", "superseded":
		it.Bucket = BucketDone
		it.CompletedAt = decidedAt
		if decidedAt == nil {
			upd := r.UpdatedAt
			it.CompletedAt = &upd
			it.Evidence = append(it.Evidence, EvidencePair{
				Label: "Completed", Value: "last update — decision time not separately recorded",
			})
		}
	default:
		it.Bucket = BucketRunning
		// Stored last-update only; no heartbeat source exists, so
		// no liveness is claimed.
		it.Evidence = append(it.Evidence, EvidencePair{
			Label: "Updated", Value: utcStamp(r.UpdatedAt),
		})
	}
	return it
}

// PlanRow mirrors the studio.plans columns the page reads.
type PlanRow struct {
	ID        string
	ProjectID string
	IntentID  string
	Version   int64
	Summary   string
	State     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// PlanItem maps one plan. Draft/proposed plans are Running;
// approved/superseded are Done. decidedAt carries the linked
// approval decision time when known, else CompletedAt stays nil.
func PlanItem(r PlanRow, decidedAt *time.Time) StudioItemView {
	it := StudioItemView{
		ID: "plan:" + r.ID, ProjectID: r.ProjectID, Kind: "plan",
		Status: r.State, Title: fmt.Sprintf("Plan v%d", r.Version),
		Summary: r.Summary, OccurredAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		Evidence: []EvidencePair{
			{Label: "Intent", Value: r.IntentID},
			{Label: "Version", Value: fmt.Sprintf("%d", r.Version)},
		},
		Reference: SourceRef{Table: "plans", ID: r.ID},
	}
	switch r.State {
	case "approved", "superseded":
		it.Bucket = BucketDone
		it.CompletedAt = decidedAt
		if decidedAt == nil {
			// No linkable approval decision: Done by last
			// update, labeled — never silently dropped.
			upd := r.UpdatedAt
			it.CompletedAt = &upd
			it.Evidence = append(it.Evidence, EvidencePair{
				Label: "Completed", Value: "last update — decision time not separately recorded",
			})
		}
	default:
		it.Bucket = BucketRunning
		it.Evidence = append(it.Evidence, EvidencePair{
			Label: "Updated", Value: utcStamp(r.UpdatedAt),
		})
	}
	return it
}

// ValidationCheck is one per-check verdict row.
type ValidationCheck struct {
	Name    string
	Verdict string
}

// ValidationRow mirrors studio.validation_runs plus its checks.
type ValidationRow struct {
	ID             string
	ProjectID      string
	SnapshotDigest string
	ValidatorSet   string
	State          string
	StartedAt      time.Time
	FinishedAt     *time.Time
	Checks         []ValidationCheck
}

// ValidationItem maps one validation run. Queued/running are
// Running; passed/failed are Done by finished_at with the exact
// verdict preserved (failed is never rendered as success).
func ValidationItem(r ValidationRow) StudioItemView {
	it := StudioItemView{
		ID: "validation:" + r.ID, ProjectID: r.ProjectID, Kind: "validation",
		Status: r.State, OccurredAt: r.StartedAt, UpdatedAt: r.StartedAt,
		Evidence: []EvidencePair{
			{Label: "Snapshot", Value: r.SnapshotDigest},
			{Label: "Set", Value: r.ValidatorSet},
		},
		Reference: SourceRef{Table: "validation_runs", ID: r.ID},
	}
	it.Title = fmt.Sprintf("Validation %s (%s)", shortID(r.ID), r.ValidatorSet)
	for _, c := range r.Checks {
		it.Evidence = append(it.Evidence, EvidencePair{
			Label: "Check " + c.Name, Value: c.Verdict,
		})
	}
	switch r.State {
	case "passed", "failed":
		it.Bucket = BucketDone
		it.CompletedAt = r.FinishedAt
		if r.FinishedAt != nil {
			it.UpdatedAt = *r.FinishedAt
		}
	default:
		it.Bucket = BucketRunning
		// validation_runs carries no updated_at: started_at is
		// the last stored instant, labeled exactly as such.
		it.Evidence = append(it.Evidence, EvidencePair{
			Label: "Started", Value: utcStamp(r.StartedAt),
		})
	}
	return it
}

// utcStamp formats one stored instant the way the strip does:
// minute precision, explicit UTC, never local.
func utcStamp(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

// SameUTCDay reports whether two instants share a UTC calendar day.
func SameUTCDay(a, b time.Time) bool {
	ay, am, ad := a.UTC().Date()
	by, bm, bd := b.UTC().Date()
	return ay == by && am == bm && ad == bd
}

func shortID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func shortDigest(d string) string {
	if len(d) > 16 {
		return d[:16] + "…"
	}
	return d
}
