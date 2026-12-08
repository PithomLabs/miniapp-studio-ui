package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// allocateLog returns the first free versioned path dir/<stem>-vN.log,
// never overwriting an existing artifact.
func allocateLog(dir, stem string) (string, error) {
	if err := os.MkdirAll(dir, 0750); err != nil {
		return "", err
	}
	for n := 1; n < 10000; n++ {
		path := filepath.Join(dir, fmt.Sprintf("%s-v%d.log", stem, n))
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path, nil
		}
	}
	return "", fmt.Errorf("gate: no free log slot in %s", dir)
}

// leakCheck scans the written artifact for secret values. On any hit
// it deletes the artifact and reports the leak: secrets never persist
// in evidence.
func leakCheck(path string, secrets []string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for _, s := range secrets {
		if s == "" {
			continue
		}
		if strings.Contains(string(raw), s) {
			_ = os.Remove(path)
			return fmt.Errorf("gate: secret leaked into %s (artifact deleted)", path)
		}
	}
	return nil
}
