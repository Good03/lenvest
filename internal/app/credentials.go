package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

const (
	tinvestTokenKey = "TINVEST_TOKEN"
	// APITokenKey holds the bearer token that clients of `lenvest serve` must send.
	APITokenKey = "LENVEST_API_TOKEN"
)

func loadTInvestToken(path string) (string, error) {
	return loadSecret(tinvestTokenKey, path)
}

// LoadSecret reads key from the environment, or else from .env in dataDir.
func LoadSecret(key, dataDir string) (string, error) {
	if dataDir == "" {
		dataDir = "."
	}
	return loadSecret(key, filepath.Join(dataDir, ".env"))
}

func loadSecret(key, path string) (string, error) {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value, nil
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("set %s in .env or in the environment", key)
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", key, err)
	}

	values, err := godotenv.Unmarshal(strings.TrimPrefix(string(data), "\uFEFF"))
	if err != nil {
		// Parser errors can include the original line and its credentials.
		return "", fmt.Errorf("invalid .env syntax")
	}
	value := strings.TrimSpace(values[key])
	if value == "" {
		return "", fmt.Errorf("set %s in .env or in the environment", key)
	}
	return value, nil
}
