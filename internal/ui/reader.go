package ui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

// Session is one authenticated operator session. TenantID comes from
// the database via session_lookup, never from the browser.
type Session struct {
	ID        string
	TenantID  string
	BindingID string
	ExpiresAt time.Time
}

// ErrNoSession reports an unknown, expired, or revoked token.
var ErrNoSession = errors.New("ui: no such session")

// Project is one tenant workspace row from studio.projects.
type Project struct {
	ID   string
	Name string
}

// ProjectFeed is every project-scoped row the page renders.
type ProjectFeed struct {
	Approvals   []ApprovalRow
	Intents     []IntentRow
	Plans       []PlanRow
	Validations []ValidationRow
}

// PageData is the assembled workspace page.
type PageData struct {
	Project    Project
	Projects   []Project
	NeedsYou   []StudioItemView
	Running    []StudioItemView
	Done       []StudioItemView
	Composer   ComposerView
	RenderedAt time.Time
}

// ComposerView carries the per-render intake form values: the CSRF
// echo and one fresh idempotency key. Neither is a credential; the
// operator token never enters the page.
type ComposerView struct {
	CSRF string
	Key  string
}

// RenderLabel stamps the footer with the render instant (UTC).
func (p PageData) RenderLabel() string {
	return p.RenderedAt.UTC().Format(time.RFC3339)
}

// Reader serves page data. Production implementation reads Studio
// Postgres; tests substitute fakes.
type Reader interface {
	LookupSession(ctx context.Context, tokenHash string) (Session, error)
	ListProjects(ctx context.Context, tenant string) ([]Project, error)
	LoadFeed(ctx context.Context, tenant, project string) (ProjectFeed, error)
}

// HashSessionToken binds a cookie token to its stored form:
// hex(sha256(token)), mirroring Studio store.HashToken so UI
// cookies validate through studio.session_lookup. Ruling R6: the
// UI module takes no dependency on the Studio module; this
// three-line contract is reimplemented and pinned by test.
func HashSessionToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// AssemblePage maps one feed into buckets. Done keeps only items
// whose completion instant falls on now's UTC calendar day; plan
// rows link to their deciding approval for an honest completed_at.
func AssemblePage(tenant, ceremonyBase, project string, feed ProjectFeed, now time.Time) PageData {
	decided := map[string]time.Time{}
	for _, a := range feed.Approvals {
		// Feed order is newest-first: keep the first (newest)
		// decision per subject, never overwrite with older ones.
		if a.DecidedAt != nil {
			if _, ok := decided[a.SubjectType+":"+a.SubjectID]; !ok {
				decided[a.SubjectType+":"+a.SubjectID] = *a.DecidedAt
			}
		}
	}
	out := PageData{Project: Project{ID: project}, RenderedAt: now.UTC()}
	keep := func(it StudioItemView) {
		switch it.Bucket {
		case BucketNeedsYou:
			out.NeedsYou = append(out.NeedsYou, it)
		case BucketRunning:
			out.Running = append(out.Running, it)
		case BucketDone:
			if it.CompletedAt != nil && SameUTCDay(*it.CompletedAt, now) {
				out.Done = append(out.Done, it)
			}
		}
	}
	for _, a := range feed.Approvals {
		keep(ApprovalItem(tenant, ceremonyBase, a, now))
	}
	for _, r := range feed.Intents {
		keep(IntentItem(r, decidedAt(decided, "intent", r.ID)))
	}
	for _, p := range feed.Plans {
		keep(PlanItem(p, decidedAt(decided, "plan", p.ID)))
	}
	for _, v := range feed.Validations {
		keep(ValidationItem(v))
	}
	return out
}

func decidedAt(decided map[string]time.Time, kind, id string) *time.Time {
	if t, ok := decided[kind+":"+id]; ok {
		out := t
		return &out
	}
	return nil
}
