package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateTTL(t *testing.T) {
	for _, ttl := range []int{1, 12, 720} {
		if err := validateTTL(ttl); err != nil {
			t.Fatalf("ttl %d: %v", ttl, err)
		}
	}
	for _, ttl := range []int{0, -1, 721, 100000} {
		if err := validateTTL(ttl); err == nil {
			t.Fatalf("ttl %d must fail", ttl)
		}
	}
}

func TestWriteTokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	if err := writeTokenFile(path, "tok-abc", false); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0600 {
		t.Fatalf("mode = %o, want 0600", fi.Mode().Perm())
	}
	// Never clobber without force.
	if err := writeTokenFile(path, "tok-def", false); err == nil {
		t.Fatal("expected refusal to overwrite without force")
	}
	if err := writeTokenFile(path, "tok-def", true); err != nil {
		t.Fatalf("force overwrite: %v", err)
	}
}
