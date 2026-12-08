package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfigDefaults(t *testing.T) {
	t.Setenv("STUDIO_UI_LISTEN", "")
	t.Setenv("STUDIO_UI_DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("STUDIO_UI_DATABASE_URL_FILE", "")
	t.Setenv("STUDIO_UI_CEREMONY_BASE", "")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.ListenAddr != "127.0.0.1:8081" {
		t.Fatalf("listen = %q", cfg.ListenAddr)
	}
	if cfg.CeremonyBase != "http://127.0.0.1:8080" {
		t.Fatalf("ceremony = %q", cfg.CeremonyBase)
	}
	if cfg.DatabaseURL == "" {
		t.Fatal("database URL missing")
	}
}

func TestLoadConfigReadsDSNFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dsn")
	if err := os.WriteFile(path, []byte("postgres://u:p@db:5432/x\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STUDIO_UI_DATABASE_URL", "")
	t.Setenv("STUDIO_UI_DATABASE_URL_FILE", path)
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.DatabaseURL != "postgres://u:p@db:5432/x" {
		t.Fatalf("dsn = %q, want trimmed file content", cfg.DatabaseURL)
	}
}

func TestLoadConfigStudioBaseDefaultsToCeremony(t *testing.T) {
	t.Setenv("STUDIO_UI_DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("STUDIO_UI_DATABASE_URL_FILE", "")
	t.Setenv("STUDIO_UI_CEREMONY_BASE", "")
	t.Setenv("STUDIO_UI_STUDIO_BASE", "")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.StudioBase != "http://127.0.0.1:8080" {
		t.Fatalf("studio base = %q, want ceremony default", cfg.StudioBase)
	}
	t.Setenv("STUDIO_UI_STUDIO_BASE", "http://studio:9090/")
	cfg, err = loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.StudioBase != "http://studio:9090" {
		t.Fatalf("studio base = %q, want trimmed override", cfg.StudioBase)
	}
}

func TestLoadConfigTrimsBaseSlash(t *testing.T) {
	t.Setenv("STUDIO_UI_LISTEN", "")
	t.Setenv("STUDIO_UI_DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("STUDIO_UI_DATABASE_URL_FILE", "")
	t.Setenv("STUDIO_UI_CEREMONY_BASE", "http://127.0.0.1:8080/")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.CeremonyBase != "http://127.0.0.1:8080" {
		t.Fatalf("ceremony = %q, want trimmed", cfg.CeremonyBase)
	}
}

func TestLoadConfigEmptyFileNamesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(path, []byte("\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STUDIO_UI_DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("STUDIO_UI_DATABASE_URL_FILE", path)
	_, err := loadConfig()
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("err = %v, want error naming the empty file", err)
	}
}

func TestBuildServerTimeouts(t *testing.T) {
	srv := buildServer(Config{ListenAddr: "127.0.0.1:8081"}, nil)
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.WriteTimeout <= 0 || srv.IdleTimeout <= 0 {
		t.Fatalf("timeouts not all set: %+v", srv)
	}
	if srv.Addr != "127.0.0.1:8081" {
		t.Fatalf("addr = %q", srv.Addr)
	}
}

func TestLoadConfigComposesDSNFromEstablishedFiles(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "dev.dsn")
	marker := filepath.Join(dir, "dev-serve.json")
	pw := filepath.Join(dir, "app-role.pw")
	os.WriteFile(base, []byte("postgres://owner:owpw@ep:5432/postgres?sslmode=require\n"), 0600)
	os.WriteFile(marker, []byte(`{"db":"studio_serve"}`), 0600)
	os.WriteFile(pw, []byte("apppw\n"), 0600)
	t.Setenv("STUDIO_UI_DATABASE_URL", "")
	t.Setenv("STUDIO_UI_DATABASE_URL_FILE", "")
	t.Setenv("STUDIO_UI_BASE_DSN_FILE", base)
	t.Setenv("STUDIO_UI_MARKER_FILE", marker)
	t.Setenv("STUDIO_UI_APP_PASSWORD_FILE", pw)
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	want := "postgres://studio_app:apppw@ep:5432/studio_serve?sslmode=require"
	if cfg.DatabaseURL != want {
		t.Fatalf("dsn = %q, want %q", cfg.DatabaseURL, want)
	}
}

func TestLoadConfigRefusesBadDSN(t *testing.T) {
	t.Setenv("STUDIO_UI_DATABASE_URL", "mysql://x")
	t.Setenv("STUDIO_UI_DATABASE_URL_FILE", "")
	if _, err := loadConfig(); err == nil {
		t.Fatal("expected error for non-postgres DSN")
	}
	t.Setenv("STUDIO_UI_DATABASE_URL", "")
	t.Setenv("STUDIO_UI_BASE_DSN_FILE", filepath.Join(t.TempDir(), "nope"))
	if _, err := loadConfig(); err == nil {
		t.Fatal("expected error for missing DSN")
	}
}
