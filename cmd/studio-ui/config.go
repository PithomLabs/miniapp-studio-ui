package main

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/PithomLabs/miniapp-studio-ui/internal/gate"
)

// Config is the UI server configuration. Secrets arrive from the
// environment or files and are never logged.
type Config struct {
	ListenAddr   string
	DatabaseURL  string
	CeremonyBase string
	// StudioBase is the Studio origin the composer relays to. It
	// defaults to the ceremony origin (same server serves both).
	StudioBase string
	// SessionTokenFile enables loopback implicit login (empty
	// disables it; browsers then need a cookie set by hand).
	SessionTokenFile string
}

func loadConfig() (Config, error) {
	cfg := Config{
		ListenAddr: firstNonEmpty(os.Getenv("STUDIO_UI_LISTEN"), "127.0.0.1:8081"),
		CeremonyBase: strings.TrimSuffix(
			firstNonEmpty(os.Getenv("STUDIO_UI_CEREMONY_BASE"), "http://127.0.0.1:8080"), "/"),
		SessionTokenFile: gate.ExpandHome(firstNonEmpty(
			os.Getenv("STUDIO_UI_SESSION_TOKEN_FILE"), gate.DefaultTokenFile)),
	}
	cfg.StudioBase = strings.TrimSuffix(
		firstNonEmpty(os.Getenv("STUDIO_UI_STUDIO_BASE"), cfg.CeremonyBase), "/")
	dsn := os.Getenv("STUDIO_UI_DATABASE_URL")
	if path := os.Getenv("STUDIO_UI_DATABASE_URL_FILE"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return Config{}, fmt.Errorf("studio-ui: read DSN file: %w", err)
		}
		if strings.TrimSpace(string(raw)) == "" {
			return Config{}, fmt.Errorf("studio-ui: DSN file %s is empty (remove it to use STUDIO_UI_DATABASE_URL)", path)
		}
		dsn = strings.TrimSpace(string(raw))
	}
	if dsn == "" {
		// Zero-transcription default: compose the app DSN from the
		// established bind/serve files, like dev serve does.
		composed, _, _, err := gate.ResolveAppDSN("",
			firstNonEmpty(os.Getenv("STUDIO_UI_BASE_DSN_FILE"), gate.DefaultBaseDSNFile),
			firstNonEmpty(os.Getenv("STUDIO_UI_MARKER_FILE"), gate.DefaultMarkerFile),
			firstNonEmpty(os.Getenv("STUDIO_UI_APP_PASSWORD_FILE"), gate.DefaultAppPasswordFile),
		)
		if err != nil {
			return Config{}, fmt.Errorf("studio-ui: database DSN must be postgres (or run task dev:serve-init first): %w", err)
		}
		dsn = composed
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return Config{}, fmt.Errorf("studio-ui: database DSN must be postgres")
	}
	cfg.DatabaseURL = dsn
	return cfg, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
