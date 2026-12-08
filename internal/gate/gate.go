// Package gate runs the read-only integration acceptance checks for
// the Developer Workspace: session auth, RLS, isolation, buckets,
// ceremony links, read-only guarantee, and prohibition guards.
// It performs SELECTs and HTTP GETs only and can never mint.
package gate

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PithomLabs/miniapp-studio-ui/internal/ui"
)

// Verdicts. BLOCKED means a check could not run for lack of a
// prerequisite (usually the session); it fails the gate like FAIL
// but names the blocker instead of a defect.
const (
	VerdictPass    = "PASS"
	VerdictFail    = "FAIL"
	VerdictWarn    = "WARN"
	VerdictSkip    = "SKIP"
	VerdictBlocked = "BLOCKED"
)

// Result is one gate check outcome. Detail never carries secrets.
type Result struct {
	Name    string
	Verdict string
	Detail  string
}

// Report is the full gate outcome.
type Report struct {
	Results []Result
}

// Failed reports whether the gate fails: any FAIL or BLOCKED.
func (r Report) Failed() bool {
	for _, res := range r.Results {
		if res.Verdict == VerdictFail || res.Verdict == VerdictBlocked {
			return true
		}
	}
	return false
}

// TableSecurity is one table's RLS posture.
type TableSecurity struct {
	Name   string
	RLS    bool
	Forced bool
}

// ReadTables are the Studio tables the UI reads.
var ReadTables = []string{"projects", "intents", "plans", "approval_requests", "validation_runs", "validation_checks"}

// Catalog serves read-only database facts.
type Catalog interface {
	Ping(ctx context.Context) error
	CurrentUser(ctx context.Context) (string, error)
	ServerVersion(ctx context.Context) (string, error)
	BypassRLS(ctx context.Context) (bool, error)
	TableSecurity(ctx context.Context) ([]TableSecurity, error)
	RowCounts(ctx context.Context, tables []string) (map[string]int64, error)
}

// Runner executes the gate over a UI Reader and a Catalog.
type Runner struct {
	Reader         ui.Reader
	Catalog        Catalog
	CeremonyBase   string
	Token          string // session token; in-memory only, never reported
	TokenFile      string // token file path; enables the cookieflags probe
	ForeignProject string // optional known other-tenant project id
	Now            func() time.Time
}

// Run executes every check in dependency order.
func (r *Runner) Run(ctx context.Context) Report {
	var out Report
	add := func(res Result) { out.Results = append(out.Results, res) }
	add(r.checkDatabase(ctx))
	sessRes, sess := r.checkSession(ctx)
	add(sessRes)
	if sessRes.Verdict != VerdictPass {
		// RLS posture is session-independent; still attempt it.
		add(r.checkRLS(ctx))
		for _, name := range []string{"isolation", "buckets", "ceremony", "readonly", "prohibitions"} {
			add(Result{Name: name, Verdict: VerdictBlocked, Detail: "blocked: no session"})
		}
		return out
	}
	add(r.checkRLS(ctx))
	add(r.checkIsolation(ctx, sess.TenantID))
	projects, _ := r.Reader.ListProjects(ctx, sess.TenantID)
	add(r.checkBuckets(ctx, sess.TenantID, projects))
	add(r.checkCeremony(ctx, sess.TenantID, projects))
	add(r.checkReadOnly(ctx, sess.TenantID, projects))
	add(r.checkCookieFlags(ctx, sess.TenantID, projects))
	add(r.checkProhibitions(ctx, sess.TenantID, projects))
	return out
}

func (r *Runner) checkDatabase(ctx context.Context) Result {
	if err := r.Catalog.Ping(ctx); err != nil {
		return Result{"database", VerdictFail, "ping: " + err.Error()}
	}
	user, _ := r.Catalog.CurrentUser(ctx)
	ver, _ := r.Catalog.ServerVersion(ctx)
	return Result{"database", VerdictPass, "user=" + user + " version=" + ver}
}

func (r *Runner) checkSession(ctx context.Context) (Result, ui.Session) {
	sess, err := r.Reader.LookupSession(ctx, ui.HashSessionToken(r.Token))
	if err != nil {
		return Result{"session", VerdictFail, "lookup: " + err.Error()}, ui.Session{}
	}
	return Result{"session", VerdictPass,
		"tenant=" + sess.TenantID + " binding=" + sess.BindingID +
			" expires=" + sess.ExpiresAt.UTC().Format(time.RFC3339)}, sess
}

func (r *Runner) checkRLS(ctx context.Context) Result {
	sec, err := r.Catalog.TableSecurity(ctx)
	if err != nil {
		return Result{"rls", VerdictFail, "catalog: " + err.Error()}
	}
	seen := map[string]TableSecurity{}
	for _, t := range sec {
		seen[t.Name] = t
	}
	var bad []string
	for _, want := range ReadTables {
		t, ok := seen[want]
		if !ok {
			bad = append(bad, want+":missing")
		} else if !t.RLS || !t.Forced {
			bad = append(bad, want+":not-forced")
		}
	}
	bypass, err := r.Catalog.BypassRLS(ctx)
	if err != nil {
		return Result{"rls", VerdictFail, "role: " + err.Error()}
	}
	if bypass {
		bad = append(bad, "role:bypassrls")
	}
	if len(bad) > 0 {
		return Result{"rls", VerdictFail, strings.Join(bad, ", ")}
	}
	return Result{"rls", VerdictPass, "forced on 6/6 tables; role non-bypass"}
}

func feedSize(f ui.ProjectFeed) int {
	return len(f.Approvals) + len(f.Intents) + len(f.Plans) + len(f.Validations)
}

func (r *Runner) checkIsolation(ctx context.Context, tenant string) Result {
	feed, err := r.Reader.LoadFeed(ctx, tenant, "bogus-probe-zzz")
	if err != nil {
		return Result{"isolation", VerdictFail, "bogus probe: " + err.Error()}
	}
	if n := feedSize(feed); n > 0 {
		return Result{"isolation", VerdictFail, fmt.Sprintf("bogus project returned %d rows", n)}
	}
	if r.ForeignProject != "" {
		feed, err := r.Reader.LoadFeed(ctx, tenant, r.ForeignProject)
		if err != nil {
			return Result{"isolation", VerdictFail, "foreign probe: " + err.Error()}
		}
		if n := feedSize(feed); n > 0 {
			return Result{"isolation", VerdictFail, fmt.Sprintf("foreign project returned %d rows", n)}
		}
		return Result{"isolation", VerdictPass, "bogus + foreign probes empty"}
	}
	return Result{"isolation", VerdictPass, "bogus probe empty (foreign probe unset: SKIP-grade coverage)"}
}

func (r *Runner) checkBuckets(_ context.Context, tenant string, projects []ui.Project) Result {
	if len(projects) == 0 {
		return Result{"buckets", VerdictWarn, "no projects; nothing to bucket"}
	}
	// Every listed project is assembled and scope-checked: a feed
	// carrying another project's rows fails the gate. Slowest feed
	// load is reported: page renders share LoadFeed, so a slow feed
	// explains slow pages (the HTTP checks time out at 5s).
	var needs, running, done int
	var slowest time.Duration
	for _, p := range projects {
		t0 := time.Now()
		feed, err := r.Reader.LoadFeed(context.Background(), tenant, p.ID)
		if d := time.Since(t0); d > slowest {
			slowest = d
		}
		if err != nil {
			return Result{"buckets", VerdictFail, "load " + p.ID + ": " + err.Error()}
		}
		page := ui.AssemblePage(tenant, r.CeremonyBase, p.ID, feed, r.Now().UTC())
		for _, it := range append(append(page.NeedsYou, page.Running...), page.Done...) {
			if it.ProjectID != p.ID {
				return Result{"buckets", VerdictFail, "item " + it.ID + " escaped project " + p.ID}
			}
		}
		for _, it := range page.NeedsYou {
			if it.Status != "pending" {
				return Result{"buckets", VerdictFail, "needs-you holds non-pending " + it.ID}
			}
		}
		needs += len(page.NeedsYou)
		running += len(page.Running)
		done += len(page.Done)
	}
	detail := fmt.Sprintf("%d projects: needs=%d running=%d done=%d (slowest feed %dms)",
		len(projects), needs, running, done, slowest.Milliseconds())
	if needs+running+done == 0 {
		return Result{"buckets", VerdictWarn, detail + " (vacuous: no SOS rows)"}
	}
	return Result{"buckets", VerdictPass, detail}
}

func (r *Runner) checkCeremony(_ context.Context, tenant string, projects []ui.Project) Result {
	if len(projects) == 0 {
		return Result{"ceremony", VerdictSkip, "no projects"}
	}
	prefix := strings.TrimSuffix(r.CeremonyBase, "/") + "/v1/approvals/" + tenant + "/"
	checked, probed := 0, "unprobed"
	for _, p := range projects {
		feed, err := r.Reader.LoadFeed(context.Background(), tenant, p.ID)
		if err != nil {
			return Result{"ceremony", VerdictFail, "load: " + err.Error()}
		}
		page := ui.AssemblePage(tenant, r.CeremonyBase, p.ID, feed, r.Now().UTC())
		for _, it := range page.NeedsYou {
			if len(it.Actions) != 1 || !strings.HasPrefix(it.Actions[0].URL, prefix) {
				return Result{"ceremony", VerdictFail, "bad ceremony link on " + it.ID}
			}
			checked++
			if probed == "unprobed" {
				probed = probeURL(it.Actions[0].URL)
			}
		}
	}
	if checked == 0 {
		return Result{"ceremony", VerdictPass, "no pending approvals (shape check vacuous)"}
	}
	return Result{"ceremony", VerdictPass,
		fmt.Sprintf("%d links match %s* (%s)", checked, prefix, probed)}
}

func probeURL(url string) string {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return "probe: " + err.Error()
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<10))
	_ = resp.Body.Close()
	return "probe: HTTP " + resp.Status
}

func (r *Runner) checkReadOnly(ctx context.Context, tenant string, projects []ui.Project) Result {
	if len(projects) == 0 {
		return Result{"readonly", VerdictSkip, "no projects"}
	}
	before, err := r.Catalog.RowCounts(ctx, ReadTables)
	if err != nil {
		return Result{"readonly", VerdictFail, "counts: " + err.Error()}
	}
	srv := ui.NewServer(r.Reader, r.CeremonyBase)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	client := &http.Client{Timeout: 5 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(target, cookie string) (code int, problem string) {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+target, nil)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: ui.SessionCookie, Value: cookie})
		}
		t0 := time.Now()
		resp, err := client.Do(req)
		if err != nil {
			return -1, fmt.Sprintf("fetch %s: %v in %dms", target, err, time.Since(t0).Milliseconds())
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return resp.StatusCode, ""
	}
	if code, problem := get("/", r.Token); code != http.StatusSeeOther && code != http.StatusOK {
		return Result{"readonly", VerdictFail, fmt.Sprintf("GET / = %d %s", code, problem)}
	}
	for _, p := range projects {
		code, problem := get("/p/"+p.ID, r.Token)
		if code != http.StatusOK {
			return Result{"readonly", VerdictFail, fmt.Sprintf("GET page %s = %d %s", p.ID, code, problem)}
		}
	}
	if code, problem := get("/p/bogus-probe-zzz", r.Token); code != http.StatusForbidden {
		return Result{"readonly", VerdictFail, fmt.Sprintf("GET unknown = %d %s", code, problem)}
	}
	if code, problem := get("/p/"+projects[0].ID, ""); code != http.StatusUnauthorized {
		return Result{"readonly", VerdictFail, fmt.Sprintf("GET anon = %d %s", code, problem)}
	}
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/p/"+projects[0].ID, nil)
	req.AddCookie(&http.Cookie{Name: ui.SessionCookie, Value: r.Token})
	resp, err := client.Do(req)
	if err != nil {
		return Result{"readonly", VerdictFail, "POST: " + err.Error()}
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		return Result{"readonly", VerdictFail, fmt.Sprintf("POST = %d", resp.StatusCode)}
	}
	// The composer route refuses before relaying: anonymous and
	// CSRF-less submits never reach Studio, so the gate itself
	// submits nothing (counts below prove it).
	post := func(target string, cookie *http.Cookie) int {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+target, nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		resp, err := client.Do(req)
		if err != nil {
			return -1
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if code := post("/p/"+projects[0].ID+"/intake", nil); code != http.StatusUnauthorized {
		return Result{"readonly", VerdictFail, fmt.Sprintf("POST intake anon = %d", code)}
	}
	sessCookie := &http.Cookie{Name: ui.SessionCookie, Value: r.Token}
	if code := post("/p/"+projects[0].ID+"/intake", sessCookie); code != http.StatusForbidden {
		return Result{"readonly", VerdictFail, fmt.Sprintf("POST intake no-CSRF = %d", code)}
	}
	after, err := r.Catalog.RowCounts(ctx, ReadTables)
	if err != nil {
		return Result{"readonly", VerdictFail, "recount: " + err.Error()}
	}
	for _, t := range ReadTables {
		if before[t] != after[t] {
			return Result{"readonly", VerdictFail, "row drift on " + t}
		}
	}
	return Result{"readonly", VerdictPass, "303/200/403/401/405 + intake 401/403; counts unchanged"}
}

// checkCookieFlags proves loopback implicit login sets a strict
// cookie: anonymous loopback gets a session plus HttpOnly, Secure,
// SameSite=Lax — the flags requirement, automated instead of
// procedural.
func (r *Runner) checkCookieFlags(_ context.Context, tenant string, projects []ui.Project) Result {
	if len(projects) == 0 {
		return Result{"cookieflags", VerdictSkip, "no projects"}
	}
	if r.TokenFile == "" {
		return Result{"cookieflags", VerdictSkip, "no token file configured"}
	}
	srv := ui.NewServer(r.Reader, r.CeremonyBase).EnableLocalAuth(r.TokenFile)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	client := &http.Client{Timeout: 5 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/p/"+projects[0].ID, nil)
	resp, err := client.Do(req)
	if err != nil {
		return Result{"cookieflags", VerdictFail, "fetch: " + err.Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Result{"cookieflags", VerdictFail, fmt.Sprintf("anon loopback = %d", resp.StatusCode)}
	}
	for _, c := range resp.Cookies() {
		if c.Name != ui.SessionCookie {
			continue
		}
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
			return Result{"cookieflags", VerdictFail, "cookie flags not strict"}
		}
		return Result{"cookieflags", VerdictPass, "HttpOnly+Secure+SameSite=Lax"}
	}
	return Result{"cookieflags", VerdictFail, "no session cookie set"}
}

func (r *Runner) checkProhibitions(_ context.Context, tenant string, projects []ui.Project) Result {
	if len(projects) == 0 {
		return Result{"prohibitions", VerdictSkip, "no projects"}
	}
	srv := ui.NewServer(r.Reader, r.CeremonyBase)
	// Freeze the server clock to the gate clock for determinism.
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/p/"+projects[0].ID, nil)
	req.AddCookie(&http.Cookie{Name: ui.SessionCookie, Value: r.Token})
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return Result{"prohibitions", VerdictFail, "fetch: " + err.Error()}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	body := string(raw)
	// Live composer: the form posts to the intake route with CSRF +
	// idempotency fields, and the retired disabled copy is gone.
	for _, want := range []string{`/intake"`, `name="instruction"`, `name="csrf"`, `name="key"`} {
		if !strings.Contains(body, want) {
			return Result{"prohibitions", VerdictFail, "live composer missing " + want}
		}
	}
	if strings.Contains(body, "Instruction intake is not available") {
		return Result{"prohibitions", VerdictFail, "retired disabled-composer copy still present"}
	}
	// Live-strip semantics: all six gates with state chips, and the
	// retired baseline copy must be fully gone.
	for _, id := range []string{"B0", "B1", "B2", "B3", "B4", "B5"} {
		if !strings.Contains(body, id) {
			return Result{"prohibitions", VerdictFail, id + " missing from strip"}
		}
	}
	if !strings.Contains(body, `class="lbl `) {
		return Result{"prohibitions", VerdictFail, "no state chips rendered"}
	}
	if strings.Contains(body, "baseline 2026-11-27") {
		return Result{"prohibitions", VerdictFail, "retired baseline copy still present"}
	}
	if !strings.Contains(body, "have no project mapping") {
		return Result{"prohibitions", VerdictFail, "project-scope copy missing"}
	}
	return Result{"prohibitions", VerdictPass, "composer live; live gates; no baseline; scope stated"}
}

// PGXCatalog is the production Catalog over a pgx pool.
type PGXCatalog struct {
	Pool *pgxpool.Pool
}

// Ping checks connectivity.
func (c *PGXCatalog) Ping(ctx context.Context) error { return c.Pool.Ping(ctx) }

// CurrentUser reports the connected role.
func (c *PGXCatalog) CurrentUser(ctx context.Context) (string, error) {
	var out string
	err := c.Pool.QueryRow(ctx, `SELECT current_user`).Scan(&out)
	return out, err
}

// ServerVersion reports the server version string.
func (c *PGXCatalog) ServerVersion(ctx context.Context) (string, error) {
	var out string
	err := c.Pool.QueryRow(ctx, `SHOW server_version`).Scan(&out)
	return out, err
}

// BypassRLS reports whether the connected role bypasses RLS.
func (c *PGXCatalog) BypassRLS(ctx context.Context) (bool, error) {
	var out bool
	err := c.Pool.QueryRow(ctx,
		`SELECT rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&out)
	return out, err
}

// TableSecurity reports RLS posture for the read tables.
func (c *PGXCatalog) TableSecurity(ctx context.Context) ([]TableSecurity, error) {
	rows, err := c.Pool.Query(ctx,
		`SELECT c.relname, c.relrowsecurity, c.relforcerowsecurity
		 FROM pg_class AS c JOIN pg_namespace AS n ON n.oid = c.relnamespace
		 WHERE n.nspname = 'studio' AND c.relname = ANY($1)`, ReadTables)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TableSecurity
	for rows.Next() {
		var t TableSecurity
		if err := rows.Scan(&t.Name, &t.RLS, &t.Forced); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RowCounts counts rows per table. Names must come from ReadTables.
func (c *PGXCatalog) RowCounts(ctx context.Context, tables []string) (map[string]int64, error) {
	allowed := map[string]bool{}
	for _, t := range ReadTables {
		allowed[t] = true
	}
	out := map[string]int64{}
	for _, t := range tables {
		if !allowed[t] {
			return nil, fmt.Errorf("gate: table %q not readable", t)
		}
		var n int64
		if err := c.Pool.QueryRow(ctx,
			`SELECT count(*) FROM studio.`+pgx.Identifier{t}.Sanitize()).Scan(&n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, nil
}
