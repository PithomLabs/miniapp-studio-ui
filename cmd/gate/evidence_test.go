package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PithomLabs/miniapp-studio-ui/internal/gate"
)

func TestAllocateLogFirstFreeN(t *testing.T) {
	dir := t.TempDir()
	first, err := allocateLog(dir, "gate-integration")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(first, "gate-integration-v1.log") {
		t.Fatalf("first = %q", first)
	}
	if err := os.WriteFile(first, []byte("v1"), 0600); err != nil {
		t.Fatal(err)
	}
	second, err := allocateLog(dir, "gate-integration")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(second, "gate-integration-v2.log") {
		t.Fatalf("second = %q, want v2 (never overwrite)", second)
	}
}

func TestLeakCheckDeletesArtifact(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gate-integration-v1.log")
	if err := os.WriteFile(path, []byte("token test-token-plaintext here"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := leakCheck(path, []string{"test-token-plaintext"}); err == nil {
		t.Fatal("expected leak error")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("leaked artifact must be deleted")
	}
}

func TestLeakCheckPassesClean(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.log")
	if err := os.WriteFile(path, []byte("PASS session tenant=a"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := leakCheck(path, []string{"test-token-plaintext", "s3cret"}); err != nil {
		t.Fatalf("clean log failed: %v", err)
	}
}

func TestReadOwnerOnlyRefusesPermissive(t *testing.T) {
	dir := t.TempDir()
	loose := filepath.Join(dir, "loose")
	if err := os.WriteFile(loose, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(loose, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := gate.ReadOwnerOnly(loose); err == nil {
		t.Fatal("expected refusal for 0644 secret file")
	}
	tight := filepath.Join(dir, "tight")
	if err := os.WriteFile(tight, []byte("s3cret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := gate.ReadOwnerOnly(tight)
	if err != nil || got != "s3cret" {
		t.Fatalf("got %q, err %v", got, err)
	}
}
