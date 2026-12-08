package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

const tinvestTokenKey = "TINVEST_TOKEN"

func loadTInvestToken(path string) (string, error) {
	if token := strings.TrimSpace(os.Getenv(tinvestTokenKey)); token != "" {
		return token, nil
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("set %s in .env or in the environment", tinvestTokenKey)
	}
	if err != nil {
		return "", fmt.Errorf("read T-Investments credentials: %w", err)
	}

	values, err := godotenv.Unmarshal(strings.TrimPrefix(string(data), "\uFEFF"))
	if err != nil {
		// Parser errors can include the original line and its credentials.
		return "", fmt.Errorf("invalid .env syntax")
	}
	token := strings.TrimSpace(values[tinvestTokenKey])
	if token == "" {
		return "", fmt.Errorf("set %s in .env or in the environment", tinvestTokenKey)
	}
	return token, nil
}
