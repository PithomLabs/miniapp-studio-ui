// Command session-mint performs one explicit owner-driven session
// issuance: it generates a token and inserts the session row via
// studio.session_create over the app-role DSN.
//
// OWNER TERMINAL ONLY. This is the human side of the deferred F1
// decision, not a service: never wire it into a server, agent, or
// CI path. The token is written to a 0600 file and never printed.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PithomLabs/miniapp-studio-ui/internal/gate"
	"github.com/PithomLabs/miniapp-studio-ui/internal/ui"
)

// Fallback serve identity, mirroring Studio devserve constants
// (serveTenant/serveBinding). Marker values win when present.
const (
	fallbackTenant  = "dev"
	fallbackBinding = "dev-operator"
)

// maxTTLHours mirrors the session_create guard (expires within 30d).
const maxTTLHours = 720

func validateTTL(hours int) error {
	if hours < 1 || hours > maxTTLHours {
		return fmt.Errorf("session-mint: ttl must be 1..%d hours", maxTTLHours)
	}
	return nil
}

// writeTokenFile stores the token owner-only, refusing to clobber an
// existing file without force.
func writeTokenFile(path, token string, force bool) error {
	if !force {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("session-mint: %s exists (use --force to rotate)", path)
		}
	}
	return os.WriteFile(path, []byte(token+"\n"), 0600)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var tenant, binding, dsnFile, baseFile, markerFile, pwFile, outFile string
	var ttl int
	var force bool
	fs := flag.NewFlagSet("session-mint", flag.ContinueOnError)
	fs.StringVar(&tenant, "tenant", "", "workspace tenant id (default: serve marker, else dev)")
	fs.StringVar(&binding, "binding", "", "operator binding id (default: serve marker, else dev-operator)")
	fs.StringVar(&dsnFile, "dsn-file", "", "0600 app-role DSN file (default: composed from established files)")
	fs.StringVar(&baseFile, "base-dsn-file", gate.DefaultBaseDSNFile, "owner branch DSN file")
	fs.StringVar(&markerFile, "marker-file", gate.DefaultMarkerFile, "serve-init marker file")
	fs.StringVar(&pwFile, "app-password-file", gate.DefaultAppPasswordFile, "app-role password file")
	fs.StringVar(&outFile, "out", gate.DefaultTokenFile, "0600 token output file")
	fs.IntVar(&ttl, "ttl-hours", 12, "session lifetime in hours")
	fs.BoolVar(&force, "force", false, "overwrite an existing token file")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return err
	}
	if err := validateTTL(ttl); err != nil {
		return err
	}
	// Zero-transcription defaults: the app DSN composes from the
	// established bind/serve files; identity comes from the serve
	// marker. Flags override only when the owner says so.
	dsn, markerTenant, markerBinding, err := gate.ResolveAppDSN(dsnFile, baseFile, markerFile, pwFile)
	if err != nil {
		return fmt.Errorf("session-mint: %w", err)
	}
	if tenant == "" {
		tenant = firstNonEmpty(markerTenant, fallbackTenant)
	}
	if binding == "" {
		binding = firstNonEmpty(markerBinding, fallbackBinding)
	}
	outFile = gate.ExpandHome(outFile)

	var tokenBytes [32]byte
	if _, err := rand.Read(tokenBytes[:]); err != nil {
		return fmt.Errorf("session-mint: random: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes[:])
	var idBytes [16]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		return fmt.Errorf("session-mint: random: %w", err)
	}
	id := hex.EncodeToString(idBytes[:])
	expires := time.Now().UTC().Add(time.Duration(ttl) * time.Hour)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("session-mint: pool: %w", err)
	}
	defer pool.Close()
	var created sql.NullString
	err = pool.QueryRow(ctx, `SELECT studio.session_create($1, $2, $3, $4, $5)`,
		id, ui.HashSessionToken(token), tenant, binding, expires).Scan(&created)
	if err != nil {
		return fmt.Errorf("session-mint: create (operator row missing or deactivated?): %w", err)
	}
	if !created.Valid {
		return fmt.Errorf("session-mint: refused (operator row missing or deactivated?)")
	}
	if err := writeTokenFile(outFile, token, force); err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(token))
	fmt.Printf("session minted for tenant %q binding %q, expires %s\ntoken file: %s (0600)\n",
		tenant, binding, expires.Format(time.RFC3339), outFile)
	fmt.Printf("fingerprint: %.12s\n", hex.EncodeToString(sum[:]))
	fmt.Println("open the UI in a loopback browser; login from this file is automatic")
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
