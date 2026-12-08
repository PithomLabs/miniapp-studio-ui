package ui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func testServer() *Server {
	decided := mustTime("2026-12-07T10:00:00Z")
	now := mustTime("2026-12-07T12:00:00Z")
	srv := NewServer(&fakeReader{
		session:  Session{ID: "s1", TenantID: "tenant-a", BindingID: "b1"},
		projects: []Project{{ID: "p1", Name: "Desk"}, {ID: "p2", Name: "Second"}},
		feed: ProjectFeed{
			Approvals: []ApprovalRow{
				{ID: "a-1", ProjectID: "p1", SubjectType: "plan", SubjectID: "pl-1",
					Digest: "sha256:xyz", State: "pending",
					ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
					CreatedAt: mustTime("2026-12-07T11:00:00Z"), UpdatedAt: mustTime("2026-12-07T11:00:00Z")},
				{ID: "a-2", ProjectID: "p1", SubjectType: "intent", SubjectID: "i-9",
					State: "approved", Approver: "owner:a", DecidedAt: &decided,
					ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
					CreatedAt: mustTime("2026-12-07T09:00:00Z"), UpdatedAt: decided},
			},
			Intents: []IntentRow{
				{ID: "i-1", ProjectID: "p1", Title: `Handle <script>alert(1)</script> invoices`,
					State: "submitted", CreatedAt: mustTime("2026-12-07T09:00:00Z"),
					UpdatedAt: mustTime("2026-12-07T09:30:00Z")},
			},
		},
	}, "http://127.0.0.1:8080")
	srv.now = func() time.Time { return now }
	return srv
}

func get(t *testing.T, h http.Handler, target, cookie string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: SessionCookie, Value: cookie})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(body)
}

func TestPageRequiresSession(t *testing.T) {
	h := testServer().Handler()
	code, body := get(t, h, "/p/p1", "")
	if code != http.StatusUnauthorized {
		t.Fatalf("code = %d, want 401", code)
	}
	if !strings.Contains(body, "ui:session-mint") {
		t.Fatalf("401 must name the mint remedy, got: %.120s", body)
	}
}

func TestLoopbackAutoLoginSetsCookie(t *testing.T) {
	dir := t.TempDir()
	tokFile := dir + "/token"
	if err := os.WriteFile(tokFile, []byte("tok-1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := testServer().EnableLocalAuth(tokFile)
	req := httptest.NewRequest(http.MethodGet, "/p/p1", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, want 200", rec.Code)
	}
	var found bool
	for _, c := range rec.Result().Cookies() {
		if c.Name != SessionCookie {
			continue
		}
		found = true
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
			t.Fatalf("cookie flags = httpOnly:%v secure:%v sameSite:%v, want all strict",
				c.HttpOnly, c.Secure, c.SameSite)
		}
		if c.Value != "tok-1" {
			t.Fatal("cookie must carry the local token")
		}
	}
	if !found {
		t.Fatal("no session cookie set")
	}
}

func TestNonLoopbackGetsNoAutoLogin(t *testing.T) {
	dir := t.TempDir()
	tokFile := dir + "/token"
	if err := os.WriteFile(tokFile, []byte("tok-1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := testServer().EnableLocalAuth(tokFile)
	req := httptest.NewRequest(http.MethodGet, "/p/p1", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("code = %d, want 401", rec.Code)
	}
}

func TestLoopbackBadLocalTokenIs401(t *testing.T) {
	srv := NewServer(&fakeReader{sessErr: errBoom}, "http://127.0.0.1:8080")
	dir := t.TempDir()
	tokFile := dir + "/token"
	if err := os.WriteFile(tokFile, []byte("tok-1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	srv.EnableLocalAuth(tokFile)
	req := httptest.NewRequest(http.MethodGet, "/p/p1", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("code = %d, want 503 (reader error, not silent 401)", rec.Code)
	}
}

func TestPageRejectsUnknownProject(t *testing.T) {
	h := testServer().Handler()
	code, _ := get(t, h, "/p/nope", "tok-1")
	if code != http.StatusForbidden {
		t.Fatalf("code = %d, want 403", code)
	}
}

func TestPageRendersBucketsAndEscapesContent(t *testing.T) {
	h := testServer().Handler()
	code, body := get(t, h, "/p/p1", "tok-1")
	if code != http.StatusOK {
		t.Fatalf("code = %d, want 200", code)
	}
	for _, want := range []string{
		"Needs you", "Running quietly", "Done today",
		"Review plan pl-1",           // pending approval
		"/v1/approvals/tenant-a/a-1", // ceremony link
		"B0", "B5",                   // strip milestones
		"Send instruction", // live composer
		"Desk",             // current project
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("page missing %q", want)
		}
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Fatal("unescaped script in page")
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Fatal("intent title not HTML-escaped")
	}
}

func TestRootRedirectsToNewestProject(t *testing.T) {
	h := testServer().Handler()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "tok-1"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("code = %d, want 303", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/p/p1" {
		t.Fatalf("location = %q, want /p/p1", loc)
	}
}

func TestReaderErrorIs503(t *testing.T) {
	srv := NewServer(&fakeReader{
		session: Session{TenantID: "tenant-a"},
		projErr: errBoom,
	}, "http://127.0.0.1:8080")
	code, body := get(t, srv.Handler(), "/p/p1", "tok-1")
	if code != http.StatusServiceUnavailable {
		t.Fatalf("code = %d, want 503", code)
	}
	if !strings.Contains(body, "unavailable") {
		t.Fatalf("503 must say unavailable, got: %.120s", body)
	}
}

var errBoom = errTest("boom")

type errTest string

func (e errTest) Error() string { return string(e) }

func TestRunningAndDoneRowsDiscloseEvidence(t *testing.T) {
	h := testServer().Handler()
	code, body := get(t, h, "/p/p1", "tok-1")
	if code != http.StatusOK {
		t.Fatalf("code = %d, want 200", code)
	}
	// a-2 (approved) is the only item carrying "Decided by".
	if !strings.Contains(body, "Decided by") {
		t.Fatal("done rows must disclose evidence")
	}
	// i-1 (running intent) must expose at least its source ref.
	if !strings.Contains(body, "intents:i-1") {
		t.Fatal("running rows must disclose source refs")
	}
}

func TestStripShowsLiveGates(t *testing.T) {
	h := testServer().Handler()
	code, body := get(t, h, "/p/p1", "tok-1")
	if code != http.StatusOK {
		t.Fatalf("code = %d, want 200", code)
	}
	// Feed: submitted intent + pending approval → B0 blocked;
	// no validations → B1 incomplete; B2–B5 unverified.
	for _, want := range []string{
		"B0", ">blocked<", "pending plan",
		"B1", ">incomplete<",
		"B2", "B3", "B4", "B5", ">unverified<",
		"no project gate",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("strip missing %q", want)
		}
	}
	if strings.Contains(body, "baseline 2026-11-27") {
		t.Fatal("baseline snapshot copy must be gone")
	}
}

func TestReceiptTimesRenderUTC(t *testing.T) {
	decided := mustTime("2026-12-07T18:00:00+08:00") // 10:00 UTC
	srv := NewServer(&fakeReader{
		session:  Session{ID: "s1", TenantID: "tenant-a"},
		projects: []Project{{ID: "p1", Name: "Desk"}},
		feed: ProjectFeed{
			Approvals: []ApprovalRow{
				{ID: "a-z", ProjectID: "p1", SubjectType: "intent", SubjectID: "i-1",
					State: "approved", DecidedAt: &decided,
					ExpiresAt: mustTime("2026-12-07T12:15:00Z"),
					CreatedAt: mustTime("2026-12-07T09:00:00Z"), UpdatedAt: decided},
			},
		},
	}, "http://127.0.0.1:8080")
	srv.now = func() time.Time { return mustTime("2026-12-07T12:00:00Z") }
	code, body := get(t, srv.Handler(), "/p/p1", "tok-1")
	if code != http.StatusOK {
		t.Fatalf("code = %d, want 200", code)
	}
	if !strings.Contains(body, "10:00am") {
		t.Fatalf("receipt must show UTC time, body: %.600s", body)
	}
	if strings.Contains(body, "6:00pm") {
		t.Fatal("receipt shows non-UTC zone time")
	}
}

func TestProjectIDsArePathEscaped(t *testing.T) {
	srv := NewServer(&fakeReader{
		session:  Session{ID: "s1", TenantID: "tenant-a"},
		projects: []Project{{ID: "a/b c", Name: "Odd"}},
	}, "http://127.0.0.1:8080")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "tok-1"})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if loc := rec.Header().Get("Location"); loc != "/p/a%2Fb%20c" {
		t.Fatalf("location = %q, want escaped", loc)
	}
	code, body := get(t, srv.Handler(), "/p/a%2Fb%20c", "tok-1")
	if code != http.StatusOK {
		t.Fatalf("escaped page code = %d, want 200", code)
	}
	if !strings.Contains(body, `href="/p/a%2Fb%20c"`) {
		t.Fatal("switcher link not escaped")
	}
}

func TestEmptyFeedRendersEmptyStates(t *testing.T) {
	srv := NewServer(&fakeReader{
		session:  Session{ID: "s1", TenantID: "tenant-a"},
		projects: []Project{{ID: "p1", Name: "Desk"}},
	}, "http://127.0.0.1:8080")
	code, body := get(t, srv.Handler(), "/p/p1", "tok-1")
	if code != http.StatusOK {
		t.Fatalf("code = %d, want 200", code)
	}
	for _, want := range []string{
		"All clear — nothing needs your attention.",
		"Nothing running right now.",
		"Nothing completed today yet.",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("page missing empty state %q", want)
		}
	}
}

func TestDBOutageIs503Not401(t *testing.T) {
	srv := NewServer(&fakeReader{sessErr: errBoom}, "http://127.0.0.1:8080")
	for _, target := range []string{"/", "/p/p1"} {
		code, body := get(t, srv.Handler(), target, "tok-1")
		if code != http.StatusServiceUnavailable {
			t.Fatalf("GET %s code = %d, want 503 on DB outage", target, code)
		}
		if strings.Contains(body, "provision") {
			t.Fatalf("GET %s must not blame provisioning on DB outage", target)
		}
	}
}

func TestRenderPageIsPure(t *testing.T) {
	feed := ProjectFeed{
		Intents: []IntentRow{{ID: "i-1", ProjectID: "p1", Title: "Do it", State: "submitted"}},
	}
	page := AssemblePage("t", "http://x", "p1", feed, mustTime("2026-12-07T12:00:00Z"))
	page.Project = Project{ID: "p1", Name: "Desk"}
	page.Projects = []Project{{ID: "p1", Name: "Desk"}}
	html, err := renderPage(page, BuildMilestoneGates(feed))
	if err != nil {
		t.Fatalf("renderPage: %v", err)
	}
	for _, want := range []string{"Desk", "Needs you", "Do it"} {
		if !strings.Contains(html, want) {
			t.Fatalf("rendered page missing %q", want)
		}
	}
}

func TestLoadFeedErrorIs503(t *testing.T) {
	srv := NewServer(&fakeReader{
		session:  Session{ID: "s1", TenantID: "tenant-a"},
		projects: []Project{{ID: "p1", Name: "Desk"}},
		feedErr:  errBoom,
	}, "http://127.0.0.1:8080")
	code, _ := get(t, srv.Handler(), "/p/p1", "tok-1")
	if code != http.StatusServiceUnavailable {
		t.Fatalf("code = %d, want 503", code)
	}
}

func TestRootZeroProjectsIsEmpty200(t *testing.T) {
	srv := NewServer(&fakeReader{
		session: Session{ID: "s1", TenantID: "tenant-a"},
	}, "http://127.0.0.1:8080")
	code, body := get(t, srv.Handler(), "/", "tok-1")
	if code != http.StatusOK {
		t.Fatalf("code = %d, want 200", code)
	}
	if !strings.Contains(body, "No projects") {
		t.Fatalf("body missing empty-projects copy: %.120s", body)
	}
}

func TestUnknownRouteIs404(t *testing.T) {
	code, _ := get(t, testServer().Handler(), "/nope", "tok-1")
	if code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404", code)
	}
}

func TestHeadPageIs200(t *testing.T) {
	h := testServer().Handler()
	req := httptest.NewRequest(http.MethodHead, "/p/p1", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "tok-1"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HEAD code = %d, want 200", rec.Code)
	}
}

func TestPageStatesProjectScope(t *testing.T) {
	h := testServer().Handler()
	code, body := get(t, h, "/p/p1", "tok-1")
	if code != http.StatusOK {
		t.Fatalf("code = %d, want 200", code)
	}
	// Mapping decision (iii): lineages disjoint — the page must say
	// so explicitly instead of silently omitting apps-lineage rows.
	for _, want := range []string{
		"Project scope:",
		"SOS records for this project only",
		"have no project mapping",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("page missing scope copy %q", want)
		}
	}
}

func TestComposerFormRendersLive(t *testing.T) {
	h := testServer().Handler()
	code, body := get(t, h, "/p/p1", "tok-1")
	if code != http.StatusOK {
		t.Fatalf("code = %d, want 200", code)
	}
	for _, want := range []string{
		`<form`, `action="/p/p1/intake"`, `name="instruction"`,
		`name="csrf"`, `name="key"`, `type="submit"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("page missing live composer %q", want)
		}
	}
	if strings.Contains(body, "Instruction intake is not available") {
		t.Fatal("disabled-composer copy must be gone")
	}
}

func postIntake(t *testing.T, h http.Handler, target, session, csrf string, form url.Values) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if session != "" {
		req.AddCookie(&http.Cookie{Name: SessionCookie, Value: session})
	}
	if csrf != "" {
		req.AddCookie(&http.Cookie{Name: CSRFCookie, Value: csrf})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(body)
}

func intakeForm(csrf, key, instruction string) url.Values {
	return url.Values{"csrf": {csrf}, "key": {key}, "instruction": {instruction}}
}

func TestCSRFCookieSetAndEchoed(t *testing.T) {
	h := testServer().Handler()
	req := httptest.NewRequest(http.MethodGet, "/p/p1", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "tok-1"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, want 200", rec.Code)
	}
	var csrf string
	var found bool
	for _, c := range rec.Result().Cookies() {
		if c.Name != CSRFCookie {
			continue
		}
		found, csrf = true, c.Value
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
			t.Fatalf("csrf flags not strict: %+v", c)
		}
	}
	if !found || csrf == "" {
		t.Fatal("GET must set a CSRF cookie")
	}
	body, _ := io.ReadAll(rec.Result().Body)
	if !strings.Contains(string(body), `name="csrf" value="`+csrf+`"`) {
		t.Fatal("form must echo the CSRF cookie value")
	}
	// Second render reuses the cookie (multi-tab safe, no rotation).
	req2 := httptest.NewRequest(http.MethodGet, "/p/p1", nil)
	req2.AddCookie(&http.Cookie{Name: SessionCookie, Value: "tok-1"})
	req2.AddCookie(&http.Cookie{Name: CSRFCookie, Value: csrf})
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	for _, c := range rec2.Result().Cookies() {
		if c.Name == CSRFCookie {
			t.Fatal("present CSRF cookie must be reused, not rotated")
		}
	}
}

func TestIntakeRouteMatrix(t *testing.T) {
	var hits int
	studio := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
	}))
	defer studio.Close()
	srv := testServer().WithStudioBase(studio.URL)
	h := srv.Handler()
	form := intakeForm("csrf-x", "123e4567-e89b-42d3-a456-426614174000", "Do it")
	if code, _ := postIntake(t, h, "/", "tok-1", "csrf-x", form); code != http.StatusMethodNotAllowed {
		t.Fatalf("POST / = %d, want 405", code)
	}
	if code, _ := postIntake(t, h, "/p/p1", "tok-1", "csrf-x", form); code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /p/p1 = %d, want 405", code)
	}
	if code, _ := get(t, h, "/p/p1/intake", "tok-1"); code != http.StatusNotFound {
		t.Fatalf("GET intake = %d, want 404", code)
	}
	if code, _ := postIntake(t, h, "/p/p1/intake", "", "csrf-x", form); code != http.StatusUnauthorized {
		t.Fatalf("anon POST = %d, want 401", code)
	}
	if code, _ := postIntake(t, h, "/p/nope/intake", "tok-1", "csrf-x", form); code != http.StatusForbidden {
		t.Fatalf("unknown project POST = %d, want 403", code)
	}
	if code, body := postIntake(t, h, "/p/p1/intake", "tok-1", "", form); code != http.StatusForbidden ||
		!strings.Contains(body, "Form expired or forged") {
		t.Fatalf("missing CSRF = %d, want 403 forged copy: %.80s", code, body)
	}
	bad := intakeForm("other", "123e4567-e89b-42d3-a456-426614174000", "Do it")
	if code, _ := postIntake(t, h, "/p/p1/intake", "tok-1", "csrf-x", bad); code != http.StatusForbidden {
		t.Fatalf("mismatched CSRF = %d, want 403", code)
	}
	if hits != 0 {
		t.Fatalf("refused submits relayed %d times, want 0 (refuse precedes relay)", hits)
	}
}

func TestValidUUIDv4Pinned(t *testing.T) {
	for _, good := range []string{
		"123e4567-e89b-42d3-a456-426614174000",
		"123E4567-E89B-42D3-A456-426614174000",
	} {
		if !validUUIDv4(good) {
			t.Fatalf("validUUIDv4(%q) = false", good)
		}
	}
	for _, bad := range []string{
		"", "nope", "123e4567-e89b-12d3-a456-426614174000", // v1
		"123e4567-e89b-42d3-c456-426614174000",  // bad variant
		"123e4567e89b42d3a456426614174000",      // no dashes
		"123e4567-e89b-42d3-a456-42661417400",   // short
		"123e4567-e89b-42d3-a456-42661417400zz", // non-hex
	} {
		if validUUIDv4(bad) {
			t.Fatalf("validUUIDv4(%q) = true", bad)
		}
	}
	k1, err := mintIdemKey()
	if err != nil {
		t.Fatal(err)
	}
	k2, err := mintIdemKey()
	if err != nil {
		t.Fatal(err)
	}
	if !validUUIDv4(k1) || !validUUIDv4(k2) || k1 == k2 {
		t.Fatalf("minted keys invalid or equal: %q %q", k1, k2)
	}
}

func TestDeriveTitle(t *testing.T) {
	if got := deriveTitle("Line one\nline two"); got != "Line one" {
		t.Fatalf("title = %q", got)
	}
	if got := deriveTitle("\n  \nReal title\nbody"); got != "Real title" {
		t.Fatalf("title skips blank lines: %q", got)
	}
	long := strings.Repeat("a", 250)
	if got := deriveTitle(long); len(got) != 200 {
		t.Fatalf("ascii title len = %d, want 200", len(got))
	}
	wide := strings.Repeat("é", 150) // 300 bytes
	got := deriveTitle(wide)
	if len(got) > 200 {
		t.Fatalf("wide title len = %d, want <= 200 bytes", len(got))
	}
	for _, r := range got {
		if r == '�' {
			t.Fatal("title cap split a rune")
		}
	}
}

func TestIntakeAcceptsViaRelay(t *testing.T) {
	const token = "tok-SECRET-xyz"
	var seenAuth, seenCT string
	var seenBody struct {
		Project   string `json:"project_id"`
		Key       string `json:"idempotency_key"`
		Title     string `json:"title"`
		Narrative string `json:"narrative_markdown"`
	}
	studio := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth, seenCT = r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		if r.URL.Path != "/v1/intake/submit" || r.Method != http.MethodPost {
			t.Errorf("relay target = %s %s", r.Method, r.URL.Path)
		}
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err := json.Unmarshal(raw, &seenBody); err != nil {
			t.Errorf("relay body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"intent_id":"in-1","version":1,"digest":"sha256:abc","state":"submitted","duplicate":false}`))
	}))
	defer studio.Close()
	srv := testServer().WithStudioBase(studio.URL)
	form := intakeForm("csrf-1", "123e4567-e89b-42d3-a456-426614174000", "Line one\nline two")
	code, body := postIntake(t, srv.Handler(), "/p/p1/intake", token, "csrf-1", form)
	if code != http.StatusOK {
		t.Fatalf("code = %d, want 200: %.200s", code, body)
	}
	for _, want := range []string{"Instruction accepted", "in-1", "sha256:abc", "submitted", "Desk"} {
		if !strings.Contains(body, want) {
			t.Fatalf("acceptance missing %q", want)
		}
	}
	if strings.Contains(body, token) {
		t.Fatal("operator token leaked into HTML")
	}
	if seenAuth != "Bearer "+token {
		t.Fatalf("relay auth = %q, want bearer operator token", seenAuth)
	}
	if seenCT != "application/json" {
		t.Fatalf("relay content-type = %q", seenCT)
	}
	if seenBody.Project != "p1" || seenBody.Title != "Line one" || seenBody.Narrative != "Line one\nline two" {
		t.Fatalf("relay body = %+v", seenBody)
	}
	if !validUUIDv4(seenBody.Key) || seenBody.Key != "123e4567-e89b-42d3-a456-426614174000" {
		t.Fatalf("relay key = %q", seenBody.Key)
	}
}

func TestIntakeConvergesOnDuplicate(t *testing.T) {
	seen := map[string]int{}
	studio := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Key string `json:"idempotency_key"`
		}
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		_ = json.Unmarshal(raw, &in)
		seen[in.Key]++
		dup := seen[in.Key] > 1
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"intent_id":"in-dup","version":1,"digest":"sha256:d","state":"submitted","duplicate":` +
			map[bool]string{true: "true", false: "false"}[dup] + `}`))
	}))
	defer studio.Close()
	h := testServer().WithStudioBase(studio.URL).Handler()
	form := intakeForm("csrf-1", "123e4567-e89b-42d3-a456-426614174000", "Do it twice")
	code1, body1 := postIntake(t, h, "/p/p1/intake", "tok-1", "csrf-1", form)
	code2, body2 := postIntake(t, h, "/p/p1/intake", "tok-1", "csrf-1", form)
	if code1 != http.StatusOK || code2 != http.StatusOK {
		t.Fatalf("codes = %d/%d, want 200/200", code1, code2)
	}
	if !strings.Contains(body1, "in-dup") || !strings.Contains(body2, "in-dup") {
		t.Fatal("both submits must reference the same intent")
	}
	if strings.Contains(body1, "Already recorded") {
		t.Fatal("first submit must not claim duplicate")
	}
	if !strings.Contains(body2, "Already recorded") {
		t.Fatal("resubmit must disclose convergence")
	}
}

func TestIntakeMapsRefusals(t *testing.T) {
	cases := []struct {
		status int
		copy   string
	}{
		{http.StatusBadRequest, "rejected the submission as invalid"},
		{http.StatusUnauthorized, "rejected the operator session"},
		{http.StatusForbidden, "no budget envelope"},
		{http.StatusNotFound, "does not know this project"},
	}
	for _, tc := range cases {
		studio := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, `{"error":"refused"}`, tc.status)
		}))
		h := testServer().WithStudioBase(studio.URL).Handler()
		form := intakeForm("csrf-1", "123e4567-e89b-42d3-a456-426614174000", "Do it")
		code, body := postIntake(t, h, "/p/p1/intake", "tok-SECRET-xyz", "csrf-1", form)
		studio.Close()
		if code != http.StatusOK {
			t.Fatalf("%d: code = %d, want 200 + refusal document", tc.status, code)
		}
		for _, want := range []string{"Instruction not accepted", tc.copy, "Nothing was recorded", "Resend with the same reference", "123e4567-e89b-42d3-a456-426614174000"} {
			if !strings.Contains(body, want) {
				t.Fatalf("%d: refusal missing %q", tc.status, want)
			}
		}
		if strings.Contains(body, "Instruction accepted") {
			t.Fatalf("%d: refusal must never read as acceptance", tc.status)
		}
		if strings.Contains(body, "tok-SECRET-xyz") {
			t.Fatalf("%d: token leaked into refusal document", tc.status)
		}
	}
}

func TestIntakeAmbiguousOnOutage(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"boom"}`, http.StatusServiceUnavailable)
	}))
	defer down.Close()
	bases := map[string]string{"503": down.URL, "unreachable": "http://127.0.0.1:1/"}
	for name, base := range bases {
		h := testServer().WithStudioBase(base).Handler()
		form := intakeForm("csrf-1", "123e4567-e89b-42d3-a456-426614174000", "Do <b>it</b>")
		code, body := postIntake(t, h, "/p/p1/intake", "tok-SECRET-xyz", "csrf-1", form)
		if code != http.StatusOK {
			t.Fatalf("%s: code = %d, want 200 + ambiguous document", name, code)
		}
		if strings.Contains(body, "tok-SECRET-xyz") {
			t.Fatalf("%s: token leaked into ambiguous document", name)
		}
		for _, want := range []string{"Instruction not accepted", "may or may not have been recorded", "converges safely", "123e4567-e89b-42d3-a456-426614174000"} {
			if !strings.Contains(body, want) {
				t.Fatalf("%s: ambiguous doc missing %q", name, want)
			}
		}
		if strings.Contains(body, "Do <b>it</b>") || !strings.Contains(body, "Do &lt;b&gt;it&lt;/b&gt;") {
			t.Fatalf("%s: retry form must escape the instruction", name)
		}
	}
}

func TestIntakeValidatesInput(t *testing.T) {
	// Unreachable base proves validation precedes relay: these 400s
	// emit no Studio traffic by construction.
	h := testServer().WithStudioBase("http://127.0.0.1:1/").Handler()
	if code, _ := postIntake(t, h, "/p/p1/intake", "tok-1", "csrf-1",
		intakeForm("csrf-1", "123e4567-e89b-42d3-a456-426614174000", "   ")); code != http.StatusBadRequest {
		t.Fatalf("empty instruction = %d, want 400", code)
	}
	if code, _ := postIntake(t, h, "/p/p1/intake", "tok-1", "csrf-1",
		intakeForm("csrf-1", "123e4567-e89b-42d3-a456-426614174000", strings.Repeat("x", 33*1024))); code != http.StatusBadRequest {
		t.Fatalf("oversize instruction = %d, want 400", code)
	}
	if code, _ := postIntake(t, h, "/p/p1/intake", "tok-1", "csrf-1",
		intakeForm("csrf-1", "not-a-uuid", "Do it")); code != http.StatusBadRequest {
		t.Fatalf("bad key = %d, want 400", code)
	}
}

func TestMutationsRefused(t *testing.T) {
	h := testServer().Handler()
	for _, target := range []string{"/", "/p/p1"} {
		req := httptest.NewRequest(http.MethodPost, target, nil)
		req.AddCookie(&http.Cookie{Name: SessionCookie, Value: "tok-1"})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("POST %s code = %d, want 405", target, rec.Code)
		}
		body, _ := io.ReadAll(rec.Result().Body)
		if !strings.Contains(string(body), "read-only") {
			t.Fatalf("POST %s must say read-only, got: %.80s", target, body)
		}
	}
}
