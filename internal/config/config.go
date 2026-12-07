package config

import (
	"os"
	"strings"
	"time"
)

// Config is the runtime configuration shared by the CLI and the dashboard.
// Collectors read it; the terminal UI does not discover endpoints itself.
type Config struct {
	SGLangURL string
	VLLMURL   string
	Interval  time.Duration
}

// Default reads optional environment overrides.
// ENGINETOP_SGLANG_URL and ENGINETOP_VLLM_URL replace the localhost ports.
func Default() Config {
	return Config{
		SGLangURL: NormalizeURL(os.Getenv("ENGINETOP_SGLANG_URL"), "http://127.0.0.1:30000"),
		VLLMURL:   NormalizeURL(os.Getenv("ENGINETOP_VLLM_URL"), "http://127.0.0.1:8000"),
		Interval:  time.Second,
	}
}

// NormalizeURL adds an http scheme when missing and trims trailing slashes.
func NormalizeURL(raw, fallback string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = fallback
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	return strings.TrimRight(raw, "/")
}
