package gate

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func TestResolveAppDSNFromEstablishedFiles(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "dev.dsn")
	marker := filepath.Join(dir, "dev-serve.json")
	pw := filepath.Join(dir, "app-role.pw")
	writeFile(t, base, "postgres://owner:owpw@ep-neon:5432/postgres?sslmode=require\n", 0600)
	writeFile(t, marker, `{"db":"studio_serve","tenant":"dev","binding":"dev-operator"}`, 0600)
	writeFile(t, pw, "apppw\n", 0600)

	dsn, tenant, binding, err := ResolveAppDSN("", base, marker, pw)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	want := "postgres://studio_app:apppw@ep-neon:5432/studio_serve?sslmode=require"
	if dsn != want {
		t.Fatalf("dsn = %q, want %q", dsn, want)
	}
	if tenant != "dev" || binding != "dev-operator" {
		t.Fatalf("identity = %q/%q, want marker values", tenant, binding)
	}
}

func TestResolveAppDSNExplicitFileWins(t *testing.T) {
	dir := t.TempDir()
	explicit := filepath.Join(dir, "other.dsn")
	writeFile(t, explicit, "postgres://u:p@h/db\n", 0600)
	dsn, _, _, err := ResolveAppDSN(explicit, "/nonexistent", "/nonexistent", "/nonexistent")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if dsn != "postgres://u:p@h/db" {
		t.Fatalf("dsn = %q", dsn)
	}
}

func TestResolveAppDSNRefusesPermissive(t *testing.T) {
	dir := t.TempDir()
	loose := filepath.Join(dir, "dev.dsn")
	writeFile(t, loose, "postgres://u:p@h/db", 0600)
	if err := os.Chmod(loose, 0644); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "m.json")
	pw := filepath.Join(dir, "pw")
	writeFile(t, marker, `{"db":"d"}`, 0600)
	writeFile(t, pw, "p", 0600)
	if _, _, _, err := ResolveAppDSN("", loose, marker, pw); err == nil {
		t.Fatal("expected refusal for 0644 base DSN")
	}
}

func TestResolveAppDSNMissingMarkerDB(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "dev.dsn")
	marker := filepath.Join(dir, "m.json")
	pw := filepath.Join(dir, "pw")
	writeFile(t, base, "postgres://u:p@h/db", 0600)
	writeFile(t, marker, `{"tenant":"dev"}`, 0600)
	writeFile(t, pw, "p", 0600)
	if _, _, _, err := ResolveAppDSN("", base, marker, pw); err == nil {
		t.Fatal("expected error for marker without db")
	}
}
