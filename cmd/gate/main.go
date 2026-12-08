// Command gate runs the read-only integration acceptance checks
// against a real Studio database. Owner-terminal only: it consumes
// owner-provisioned credentials and reports into versioned evidence.
// It performs SELECTs and HTTP GETs exclusively and cannot mint.
package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PithomLabs/miniapp-studio-ui/internal/gate"
	"github.com/PithomLabs/miniapp-studio-ui/internal/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "gate: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	evidenceDir := firstNonEmpty(os.Getenv("STUDIO_UI_GATE_EVIDENCE_DIR"),
		"../miniapp-studio/plans/prompt80/evidence/")
	ceremonyBase := firstNonEmpty(os.Getenv("STUDIO_UI_CEREMONY_BASE"), "http://127.0.0.1:8080")
	foreign := os.Getenv("STUDIO_UI_GATE_FOREIGN_PROJECT")

	// Zero-transcription defaults: the app DSN composes from the
	// established bind/serve files; the token comes from the mint
	// helper's output file. All paths overridable, never hand-made.
	dsn, _, _, err := gate.ResolveAppDSN(
		os.Getenv("STUDIO_UI_GATE_DSN_FILE"),
		firstNonEmpty(os.Getenv("STUDIO_UI_GATE_BASE_DSN_FILE"), gate.DefaultBaseDSNFile),
		firstNonEmpty(os.Getenv("STUDIO_UI_GATE_MARKER_FILE"), gate.DefaultMarkerFile),
		firstNonEmpty(os.Getenv("STUDIO_UI_GATE_APP_PASSWORD_FILE"), gate.DefaultAppPasswordFile),
	)
	if err != nil {
		return fmt.Errorf("dsn: %w", err)
	}
	tokenFile := gate.ExpandHome(firstNonEmpty(
		os.Getenv("STUDIO_UI_GATE_TOKEN_FILE"), gate.DefaultTokenFile))
	token, err := gate.ReadOwnerOnly(tokenFile)
	if err != nil {
		return fmt.Errorf("token: %w (mint one: task ui:session-mint)", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("pool: %w", err)
	}
	defer pool.Close()

	r := &gate.Runner{
		Reader: ui.NewPGReader(pool), Catalog: &gate.PGXCatalog{Pool: pool},
		CeremonyBase: ceremonyBase, Token: token, TokenFile: tokenFile,
		ForeignProject: foreign, Now: time.Now,
	}
	rep := r.Run(ctx)

	path, err := allocateLog(evidenceDir, "gate-integration")
	if err != nil {
		return err
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "# Integration gate evidence\n\ndate: %s\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&sb, "ceremony_base: %s\nforeign_probe: %v\n", ceremonyBase, foreign != "")
	fmt.Fprintf(&sb, "ui fingerprint: %s\n", moduleFingerprint())
	for _, res := range rep.Results {
		fmt.Fprintf(&sb, "\n## %s: %s\n%s\n", res.Name, res.Verdict, res.Detail)
	}
	exit := 0
	if rep.Failed() {
		exit = 1
	}
	fmt.Fprintf(&sb, "\nexit: %d\n", exit)
	if err := os.WriteFile(path, []byte(sb.String()), 0600); err != nil {
		return err
	}
	if err := leakCheck(path, leakValues(dsn, token)); err != nil {
		return err
	}
	fmt.Printf("transcript: %s (exit %d)\n", path, exit)
	if exit != 0 {
		return fmt.Errorf("gate failed (see transcript)")
	}
	return nil
}

// leakValues returns the secret strings that must never appear in
// evidence: the token plus the DSN password in decoded and raw form.
// The full DSN is covered by the password check plus the fact that
// only user/host fragments are ever written (usernames are not
// secret, but the password substring match is the load-bearing one).
func leakValues(dsn, token string) []string {
	out := []string{token}
	if u, err := url.Parse(dsn); err == nil && u.User != nil {
		if pw, ok := u.User.Password(); ok {
			out = append(out, pw)
		}
		// Raw userinfo too (covers encoded passwords); the
		// username alone is never scanned (it legitimately
		// appears in the database detail line).
		if raw := u.User.String(); strings.Contains(raw, ":") {
			out = append(out, raw)
		}
	}
	return out
}

// moduleFingerprint hashes the module's source files for evidence
// headers. Best-effort: an error yields "unavailable", never a fail.
func moduleFingerprint() string {
	var files []string
	_ = filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() &&
			(strings.HasSuffix(path, ".go") || filepath.Base(path) == "go.mod" || filepath.Base(path) == "go.sum") {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	h := sha256.New()
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return "unavailable"
		}
		h.Write(raw)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
