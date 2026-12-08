package gate

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PithomLabs/miniapp-studio-ui/internal/ui"
)

type fakeReader struct {
	session  ui.Session
	sessErr  error
	projects []ui.Project
	projErr  error
	feeds    map[string]ui.ProjectFeed
	feedErr  error
}

func (f *fakeReader) LookupSession(_ context.Context, _ string) (ui.Session, error) {
	return f.session, f.sessErr
}

func (f *fakeReader) ListProjects(_ context.Context, _ string) ([]ui.Project, error) {
	return f.projects, f.projErr
}

func (f *fakeReader) LoadFeed(_ context.Context, _, project string) (ui.ProjectFeed, error) {
	if f.feedErr != nil {
		return ui.ProjectFeed{}, f.feedErr
	}
	return f.feeds[project], nil
}

type fakeCatalog struct {
	sec     []TableSecurity
	secErr  error
	bypass  bool
	counts  map[string]int64
	counts2 map[string]int64
	calls   int
}

func (f *fakeCatalog) TableSecurity(_ context.Context) ([]TableSecurity, error) {
	return f.sec, f.secErr
}

func (f *fakeCatalog) BypassRLS(_ context.Context) (bool, error) { return f.bypass, nil }

func (f *fakeCatalog) RowCounts(_ context.Context, _ []string) (map[string]int64, error) {
	f.calls++
	if f.calls > 1 && f.counts2 != nil {
		return f.counts2, nil
	}
	return f.counts, nil
}

func (f *fakeCatalog) ServerVersion(_ context.Context) (string, error) { return "18.0", nil }
func (f *fakeCatalog) CurrentUser(_ context.Context) (string, error)   { return "studio_app", nil }
func (f *fakeCatalog) Ping(_ context.Context) error                    { return nil }

func testRunner() *Runner {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	return &Runner{
		Reader: &fakeReader{
			session:  ui.Session{ID: "s1", TenantID: "tenant-a", BindingID: "b1"},
			projects: []ui.Project{{ID: "p1", Name: "Desk"}},
			feeds: map[string]ui.ProjectFeed{
				"p1": {
					Approvals: []ui.ApprovalRow{{
						ID: "a-1", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-1",
						State: "pending", ExpiresAt: now.Add(15 * time.Minute),
						CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour),
					}},
				},
			},
		},
		Catalog: &fakeCatalog{
			sec: []TableSecurity{
				{Name: "projects", RLS: true, Forced: true},
				{Name: "intents", RLS: true, Forced: true},
				{Name: "plans", RLS: true, Forced: true},
				{Name: "approval_requests", RLS: true, Forced: true},
				{Name: "validation_runs", RLS: true, Forced: true},
				{Name: "validation_checks", RLS: true, Forced: true},
			},
			counts: map[string]int64{"projects": 1},
		},
		CeremonyBase: "http://127.0.0.1:8080",
		Token:        "test-token-plaintext",
		Now:          func() time.Time { return now },
	}
}

func runCheck(t *testing.T, r *Runner, name string) Result {
	t.Helper()
	rep := r.Run(context.Background())
	for _, res := range rep.Results {
		if res.Name == name {
			return res
		}
	}
	t.Fatalf("no result named %q in %+v", name, rep.Results)
	return Result{}
}

func TestGateSessionPassAndFail(t *testing.T) {
	if res := runCheck(t, testRunner(), "session"); res.Verdict != VerdictPass {
		t.Fatalf("session = %v, want PASS", res)
	}
	bad := testRunner()
	bad.Reader.(*fakeReader).sessErr = ui.ErrNoSession
	if res := runCheck(t, bad, "session"); res.Verdict != VerdictFail {
		t.Fatalf("bad session = %v, want FAIL", res)
	}
}

func TestGateIsolationDetectsForeignRows(t *testing.T) {
	if res := runCheck(t, testRunner(), "isolation"); res.Verdict != VerdictPass {
		t.Fatalf("isolation = %v, want PASS", res)
	}
	leaky := testRunner()
	// Bogus project returns rows: the reader leaks across scope.
	leaky.Reader.(*fakeReader).feeds["bogus-probe-zzz"] = ui.ProjectFeed{
		Intents: []ui.IntentRow{{ID: "evil", ProjectID: "pb"}},
	}
	if res := runCheck(t, leaky, "isolation"); res.Verdict != VerdictFail {
		t.Fatalf("leaky isolation = %v, want FAIL", res)
	}
}

func TestGateRLSRequiresForced(t *testing.T) {
	if res := runCheck(t, testRunner(), "rls"); res.Verdict != VerdictPass {
		t.Fatalf("rls = %v, want PASS", res)
	}
	soft := testRunner()
	soft.Catalog.(*fakeCatalog).sec[0].Forced = false
	if res := runCheck(t, soft, "rls"); res.Verdict != VerdictFail {
		t.Fatalf("unforced rls = %v, want FAIL", res)
	}
	bypass := testRunner()
	bypass.Catalog.(*fakeCatalog).bypass = true
	if res := runCheck(t, bypass, "rls"); res.Verdict != VerdictFail {
		t.Fatalf("bypass role = %v, want FAIL", res)
	}
}

func TestGateBucketsWarnWhenEmpty(t *testing.T) {
	if res := runCheck(t, testRunner(), "buckets"); res.Verdict != VerdictPass {
		t.Fatalf("buckets = %v, want PASS", res)
	}
	empty := testRunner()
	empty.Reader.(*fakeReader).feeds = map[string]ui.ProjectFeed{}
	if res := runCheck(t, empty, "buckets"); res.Verdict != VerdictWarn {
		t.Fatalf("empty buckets = %v, want WARN", res)
	}
}

func TestGateBucketsChecksEveryProject(t *testing.T) {
	r := testRunner()
	r.Reader.(*fakeReader).projects = []ui.Project{{ID: "p1", Name: "A"}, {ID: "p2", Name: "B"}}
	// Leaky reader: project B's feed carries project A's rows.
	r.Reader.(*fakeReader).feeds["p2"] = ui.ProjectFeed{
		Intents: []ui.IntentRow{{ID: "x", ProjectID: "p1"}},
	}
	if res := runCheck(t, r, "buckets"); res.Verdict != VerdictFail {
		t.Fatalf("cross-project feed = %v, want FAIL", res)
	}
}

func TestGateReadOnlyDetectsDrift(t *testing.T) {
	if res := runCheck(t, testRunner(), "readonly"); res.Verdict != VerdictPass {
		t.Fatalf("readonly = %v, want PASS", res)
	}
	drift := testRunner()
	drift.Catalog.(*fakeCatalog).counts2 = map[string]int64{"projects": 2}
	if res := runCheck(t, drift, "readonly"); res.Verdict != VerdictFail {
		t.Fatalf("drifted counts = %v, want FAIL", res)
	}
}

func TestGateCookieFlagsAsserted(t *testing.T) {
	dir := t.TempDir()
	tokFile := dir + "/token"
	if err := os.WriteFile(tokFile, []byte("test-token-plaintext\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r := testRunner()
	r.TokenFile = tokFile
	if res := runCheck(t, r, "cookieflags"); res.Verdict != VerdictPass {
		t.Fatalf("cookieflags = %v, want PASS", res)
	}
}

func TestGateProhibitionsAssertLiveStrip(t *testing.T) {
	if res := runCheck(t, testRunner(), "prohibitions"); res.Verdict != VerdictPass {
		t.Fatalf("prohibitions = %v, want PASS", res)
	}
}

func TestGateReportNeverContainsToken(t *testing.T) {
	rep := testRunner().Run(context.Background())
	var sb strings.Builder
	for _, res := range rep.Results {
		sb.WriteString(res.Name + res.Verdict + res.Detail)
	}
	if strings.Contains(sb.String(), "test-token-plaintext") {
		t.Fatal("report leaks the session token")
	}
}
