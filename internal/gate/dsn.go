package gate

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// Established Studio file homes (see miniapp-studio Taskfile.dev.yml
// and cmd/studio/devserve.go). The gate and mint helpers consume
// these in place — zero transcription, no new secret locations.
//
// NOTE: $HOME/.config/miniapp-studio/* is also where the owner
// directive 2026-12-05 requires Studio-owned state to live; nothing
// secret ever lands in either repo.
const (
	// DefaultBaseDSNFile holds the owner branch DSN (0600).
	DefaultBaseDSNFile = "$HOME/.config/miniapp-studio/dev.dsn"
	// DefaultMarkerFile is the serve-init record {db, tenant, binding}.
	DefaultMarkerFile = "$HOME/.config/miniapp-studio/dev-serve.json"
	// DefaultAppPasswordFile holds the studio_app role password (0600).
	DefaultAppPasswordFile = "$HOME/.config/miniapp-studio/app-role.pw"
	// DefaultTokenFile receives minted session tokens (0600).
	DefaultTokenFile = "$HOME/.config/miniapp-studio/ui-gate-session.token"
	// AppRoleName mirrors Studio store.AppRoleName (R6: no Studio dep).
	AppRoleName = "studio_app"
)

// ExpandHome resolves a leading $HOME against the process home.
func ExpandHome(path string) string {
	if rest, ok := strings.CutPrefix(path, "$HOME/"); ok {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return home + "/" + rest
		}
	}
	return path
}

// ResolveAppDSN returns the app-role DSN plus the marker identity.
// With explicit != "" it reads that DSN file directly (override
// path). Otherwise it composes the app DSN from the established
// base-DSN + marker + app-password files, mirroring Studio
// serveDSNs: same path rewrite, same userinfo swap.
func ResolveAppDSN(explicit, baseFile, markerFile, pwFile string) (dsn, tenant, binding string, err error) {
	if explicit != "" {
		dsn, err = ReadOwnerOnly(explicit)
		return dsn, "", "", err
	}
	base, err := ReadOwnerOnly(ExpandHome(baseFile))
	if err != nil {
		return "", "", "", fmt.Errorf("base dsn: %w", err)
	}
	marker, err := ReadOwnerOnly(ExpandHome(markerFile))
	if err != nil {
		return "", "", "", fmt.Errorf("marker: %w (run task dev:serve-init first?)", err)
	}
	var doc struct {
		DB      string `json:"db"`
		Tenant  string `json:"tenant"`
		Binding string `json:"binding"`
	}
	if err := json.Unmarshal([]byte(marker), &doc); err != nil {
		return "", "", "", fmt.Errorf("marker: parse: %w", err)
	}
	if doc.DB == "" {
		return "", "", "", fmt.Errorf("marker: missing db (run task dev:serve-init first?)")
	}
	pw, err := ReadOwnerOnly(ExpandHome(pwFile))
	if err != nil {
		return "", "", "", fmt.Errorf("app password: %w", err)
	}
	parsed, err := url.Parse(base)
	if err != nil {
		return "", "", "", fmt.Errorf("base dsn: parse: %w", err)
	}
	parsed.Path = "/" + doc.DB
	parsed.User = url.UserPassword(AppRoleName, pw)
	return parsed.String(), doc.Tenant, doc.Binding, nil
}

// ReadOwnerOnly reads a credential file, refusing anything not
// owner-only, and trims surrounding whitespace.
func ReadOwnerOnly(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if fi.Mode().Perm()&0077 != 0 {
		return "", fmt.Errorf("%s must be owner-only (0600), has %o", path, fi.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(string(raw))
	if out == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return out, nil
}
