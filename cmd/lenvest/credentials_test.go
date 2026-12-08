package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadTInvestToken(t *testing.T) {
	t.Setenv(tinvestTokenKey, "")
	path := filepath.Join(t.TempDir(), ".env")
	if _, err := loadTInvestToken(path); err == nil {
		t.Fatal("expected an error for a missing token")
	}

	if err := os.WriteFile(path, []byte("\uFEFFexport TINVEST_TOKEN='file-token'\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if token, err := loadTInvestToken(path); err != nil || token != "file-token" {
		t.Fatalf("failed to read the quoted token from .env: %v", err)
	}

	if err := os.WriteFile(path, []byte("TINVEST_TOKEN='secret-marker"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadTInvestToken(path); err == nil || strings.Contains(err.Error(), "secret-marker") {
		t.Fatal("expected a parse error that omits the token")
	}

	t.Setenv(tinvestTokenKey, "environment-token")
	if token, err := loadTInvestToken(path); err != nil || token != "environment-token" {
		t.Fatalf("environment variable did not take precedence: %v", err)
	}
}
