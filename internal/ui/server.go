package ui

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// writeSessionError maps session failures honestly: unknown tokens
// are 401 (provisioning guidance), while database failures are 503
// (outage guidance). A DB outage must never masquerade as a
// missing session.
func writeSessionError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNoSession) {
		writeUnauthorized(w)
		return
	}
	writeUnavailable(w, err)
}

// SessionCookie carries the opaque operator session token. Sessions
// are provisioned owner-side; this server validates them through
// studio.session_lookup and never mints (F1 stays open).
const SessionCookie = "studio_session"

// Server serves the workspace page. Reads render from Studio
// Postgres; the single composer route relays to Studio's intake
// endpoint over HTTP. The UI holds no write privileges anywhere.
type Server struct {
	reader       Reader
	ceremonyBase string
	studioBase   string
	client       *http.Client
	now          func() time.Time
	// localTokenFile, when set, holds an owner-minted session token
	// (0600). Loopback browsers without a cookie are logged in from
	// it implicitly and handed a strict cookie — zero transcription,
	// no issuance (F1 untouched: the file must already exist).
	localTokenFile string
}

// NewServer wires a Server over any Reader. The Studio relay base
// defaults to the ceremony base (same server serves both).
func NewServer(r Reader, ceremonyBase string) *Server {
	return &Server{reader: r, ceremonyBase: ceremonyBase, studioBase: ceremonyBase,
		client: &http.Client{Timeout: 10 * time.Second}, now: time.Now}
}

// WithStudioBase overrides the Studio relay base (tests point it at
// a fake; production uses the ceremony origin).
func (s *Server) WithStudioBase(base string) *Server {
	s.studioBase = strings.TrimSuffix(base, "/")
	return s
}

// EnableLocalAuth turns on loopback implicit login from tokenFile.
func (s *Server) EnableLocalAuth(tokenFile string) *Server {
	s.localTokenFile = tokenFile
	return s
}

// Handler returns the route tree: project pages (GET) plus the one
// composer relay route (POST). Every other POST is refused with an
// explicit message rather than the mux default.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.handleRoot)
	mux.HandleFunc("GET /p/{id}", s.handlePage)
	mux.HandleFunc("POST /p/{id}/intake", s.handleIntake)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			mux.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodPost && isIntakePath(r.URL.Path) {
			mux.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusMethodNotAllowed)
		_, _ = w.Write([]byte("read-only workspace: mutations are not served here"))
	})
}

// isIntakePath reports whether p is exactly /p/{id}/intake with a
// non-empty single-segment id.
func isIntakePath(p string) bool {
	rest, ok := strings.CutPrefix(p, "/p/")
	if !ok {
		return false
	}
	id, end, ok := strings.Cut(rest, "/")
	return ok && id != "" && end == "intake" && !strings.Contains(id, "/")
}

func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) (Session, string, error) {
	if c, err := r.Cookie(SessionCookie); err == nil && c.Value != "" {
		sess, err := s.reader.LookupSession(r.Context(), HashSessionToken(c.Value))
		return sess, c.Value, err
	}
	// No cookie: loopback browsers implicitly log in from the local
	// owner-minted token file (if configured) and receive a strict
	// cookie. A present-but-invalid cookie never falls back here:
	// expiry and revocation must stay visible, not silently heal.
	if s.localTokenFile == "" || !isLoopback(r) {
		return Session{}, "", ErrNoSession
	}
	raw, err := os.ReadFile(s.localTokenFile)
	if err != nil {
		return Session{}, "", ErrNoSession
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return Session{}, "", ErrNoSession
	}
	sess, err := s.reader.LookupSession(r.Context(), HashSessionToken(token))
	if err != nil {
		return Session{}, "", err
	}
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: token,
		Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	return sess, token, nil
}

// isLoopback reports whether the caller arrived over loopback,
// mirroring the ceremony's per-request enforcement.
func isLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

// handleRoot redirects to the newest project (reader order), so the
// page URL always names its project (R7). Empty tenants get an
// honest empty page instead of a redirect to nothing.
func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	// "GET /" is a catch-all: only the exact root redirects,
	// everything else is 404 (before auth: no oracle either way).
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	sess, _, err := s.authenticate(w, r)
	if err != nil {
		writeSessionError(w, err)
		return
	}
	projects, err := s.reader.ListProjects(r.Context(), sess.TenantID)
	if err != nil {
		writeUnavailable(w, err)
		return
	}
	if len(projects) == 0 {
		writeEmpty(w, "No projects in this workspace.")
		return
	}
	http.Redirect(w, r, "/p/"+url.PathEscape(projects[0].ID), http.StatusSeeOther)
}

// handlePage renders one project workspace. Unknown IDs answer 403
// without distinguishing absent from foreign (no existence oracle).
func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	sess, _, err := s.authenticate(w, r)
	if err != nil {
		writeSessionError(w, err)
		return
	}
	projects, err := s.reader.ListProjects(r.Context(), sess.TenantID)
	if err != nil {
		writeUnavailable(w, err)
		return
	}
	id := r.PathValue("id")
	var current *Project
	for i := range projects {
		if projects[i].ID == id {
			current = &projects[i]
		}
	}
	if current == nil {
		writeForbidden(w)
		return
	}
	feed, err := s.reader.LoadFeed(r.Context(), sess.TenantID, id)
	if err != nil {
		writeUnavailable(w, err)
		return
	}
	csrf, err := s.ensureCSRF(w, r)
	if err != nil {
		writeUnavailable(w, err)
		return
	}
	key, err := mintIdemKey()
	if err != nil {
		writeUnavailable(w, err)
		return
	}
	page := AssemblePage(sess.TenantID, s.ceremonyBase, id, feed, s.now().UTC())
	page.Project = *current
	page.Projects = projects
	page.Composer = ComposerView{CSRF: csrf, Key: key}
	writePage(w, page, BuildMilestoneGates(feed))
}

// SessionCookie carries the opaque operator session token (see
// authenticate). CSRFCookie carries the double-submit CSRF token:
// the server echoes the cookie value into the composer form and
// compares both on POST. No server state, no new secrets.
const CSRFCookie = "studio_csrf"

// ensureCSRF returns the request's CSRF token, minting and setting
// the cookie when absent. The cookie persists across renders so
// concurrent tabs share one token (per-render rotation would
// 403 all but the newest tab).
func (s *Server) ensureCSRF(w http.ResponseWriter, r *http.Request) (string, error) {
	if c, err := r.Cookie(CSRFCookie); err == nil && c.Value != "" {
		return c.Value, nil
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw[:])
	http.SetCookie(w, &http.Cookie{Name: CSRFCookie, Value: token,
		Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	return token, nil
}

// mintIdemKey mints one UUID v4 idempotency key per form render.
// Double-click and back-button resubmits carry the same key and
// converge server-side instead of duplicating work.
func mintIdemKey() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	return hex.EncodeToString(raw[:4]) + "-" + hex.EncodeToString(raw[4:6]) + "-" +
		hex.EncodeToString(raw[6:8]) + "-" + hex.EncodeToString(raw[8:10]) + "-" +
		hex.EncodeToString(raw[10:]), nil
}

// validUUIDv4 mirrors Studio's idempotency-key rule (R6: no Studio
// import, so the check is reimplemented and pinned by test).
func validUUIDv4(key string) bool {
	if len(key) != 36 {
		return false
	}
	for i, c := range key {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return key[14] == '4' && strings.ContainsRune("89abAB", rune(key[19]))
}

// Intake size contract, mirroring mcp.IntentSubmitRequest.
const (
	maxInstructionBytes = 32 * 1024
	maxIntakeFormBytes  = 128 * 1024
	maxTitleBytes       = 200
)

// handleIntake relays one project-scoped instruction to Studio's
// intake endpoint. The operator session (cookie) authenticates, the
// project allow-list authorizes, CSRF + sizes validate — then the
// server relays with the operator's token as bearer. Studio
// revalidates everything independently; the UI trusts only a 200
// receipt, and renders every other outcome explicitly.
func (s *Server) handleIntake(w http.ResponseWriter, r *http.Request) {
	sess, token, err := s.authenticate(w, r)
	if err != nil {
		writeSessionError(w, err)
		return
	}
	projects, err := s.reader.ListProjects(r.Context(), sess.TenantID)
	if err != nil {
		writeUnavailable(w, err)
		return
	}
	id := r.PathValue("id")
	var current *Project
	for i := range projects {
		if projects[i].ID == id {
			current = &projects[i]
		}
	}
	if current == nil {
		writeForbidden(w)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxIntakeFormBytes)
	if err := r.ParseForm(); err != nil {
		writeBadRequest(w, "form too large or unreadable")
		return
	}
	csrfCookie, _ := r.Cookie(CSRFCookie)
	if csrfCookie == nil || csrfCookie.Value == "" || r.PostFormValue("csrf") == "" ||
		subtle.ConstantTimeCompare([]byte(csrfCookie.Value), []byte(r.PostFormValue("csrf"))) != 1 {
		writeCSRFRefused(w)
		return
	}
	key := r.PostFormValue("key")
	if !validUUIDv4(key) {
		writeBadRequest(w, "idempotency key missing or malformed — reload the project page")
		return
	}
	instruction := r.PostFormValue("instruction")
	if strings.TrimSpace(instruction) == "" {
		writeBadRequest(w, "instruction is required")
		return
	}
	if len(instruction) > maxInstructionBytes {
		writeBadRequest(w, "instruction over 32KiB")
		return
	}
	title := deriveTitle(instruction)
	rec, code, err := s.relayIntake(r.Context(), token, id, key, title, instruction)
	if err != nil || code != http.StatusOK {
		writeIntakeUnconfirmed(w, *current, csrfCookie.Value, key, instruction, StudioProblem(code))
		return
	}
	if !rec.Accepted() {
		writeIntakeUnconfirmed(w, *current, csrfCookie.Value, key, instruction,
			"Studio answered 200 without a usable receipt — the instruction may or may not have been recorded.")
		return
	}
	writeIntakeAccepted(w, *current, rec)
}

// deriveTitle takes the first non-empty instruction line, capped at
// the 200-byte title contract on a rune boundary.
func deriveTitle(instruction string) string {
	for _, line := range strings.Split(instruction, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return capBytes(t, maxTitleBytes)
		}
	}
	return ""
}

func capBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		l := utf8.RuneLen(r)
		if b.Len()+l > n {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

// intakeReceipt is Studio's acceptance reference. Accepted requires
// the load-bearing fields: id, digest, submitted state.
func (rec intakeReceipt) Accepted() bool {
	return rec.IntentID != "" && rec.Digest != "" && rec.State == "submitted"
}

type intakeReceipt struct {
	IntentID  string `json:"intent_id"`
	Version   int64  `json:"version"`
	Digest    string `json:"digest"`
	State     string `json:"state"`
	Duplicate bool   `json:"duplicate"`
}

// relayIntake POSTs one instruction to Studio and decodes the
// receipt. It returns Studio's status code verbatim; transport and
// decode failures return code 0 with the cause. The token travels
// only in the Authorization header, never in a URL or body.
func (s *Server) relayIntake(ctx context.Context, token, project, key, title, narrative string) (intakeReceipt, int, error) {
	var rec intakeReceipt
	raw, err := json.Marshal(map[string]string{
		"project_id": project, "idempotency_key": key,
		"title": title, "narrative_markdown": narrative,
	})
	if err != nil {
		return rec, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		s.studioBase+"/v1/intake/submit", bytes.NewReader(raw))
	if err != nil {
		return rec, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := s.client.Do(req)
	if err != nil {
		return rec, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return rec, resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		return rec, resp.StatusCode, nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rec); err != nil {
		return rec, resp.StatusCode, err
	}
	return rec, resp.StatusCode, nil
}

// StudioProblem maps a relay outcome to honest user-facing copy.
// Definitive Studio refusals (nothing was written — validation,
// auth, project, and budget checks all precede the insert) say so.
// Anything ambiguous (outage, 5xx, undecodable) says the outcome is
// unknown and the same reference retries safely.
func StudioProblem(code int) string {
	switch code {
	case http.StatusBadRequest:
		return "Studio rejected the submission as invalid. Nothing was recorded — correct the instruction and resend."
	case http.StatusUnauthorized:
		return "Studio rejected the operator session (it may have expired or been revoked after this page loaded). Nothing was recorded — reload the project page to re-authenticate, then resend."
	case http.StatusForbidden:
		return "Studio refused: this tenant has no budget envelope for new intents. Nothing was recorded — ask the owner to provision one, then resend."
	case http.StatusNotFound:
		return "Studio does not know this project under your tenant. Nothing was recorded."
	case http.StatusOK:
		return "Studio answered without a usable receipt. The instruction may or may not have been recorded — resubmitting with the same reference converges safely instead of duplicating."
	default:
		return "Studio did not confirm receipt — the instruction may or may not have been recorded. Resubmitting with the same reference converges safely instead of duplicating."
	}
}
