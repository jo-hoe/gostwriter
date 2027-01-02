package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigExampleParses loads the repository's config.example.yaml through the
// real Load path (with credentials stubbed via env) to guard that the example,
// including the commented-structure B2 target section, stays valid.
func TestConfigExampleParses(t *testing.T) {
	examplePath, err := filepath.Abs(filepath.Join("..", "..", "config.example.yaml"))
	if err != nil {
		t.Fatalf("resolve example path: %v", err)
	}
	raw, err := os.ReadFile(examplePath) // #nosec G304 -- fixed test path
	if err != nil {
		t.Fatalf("read example: %v", err)
	}

	// Stub credentials referenced via ${...} so enabled targets validate, and
	// force the mock LLM so no provider endpoint is contacted.
	t.Setenv("GITHUB_TOKEN", "dummy-token")
	t.Setenv("B2_KEY_ID", "dummy-key")
	t.Setenv("B2_APPLICATION_KEY_BASE64", "ZHVtbXktc2VjcmV0") // base64("dummy-secret")

	dir := t.TempDir()
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	content = strings.Replace(content, `provider: "openai"`, `provider: "mock"`, 1)
	content = strings.Replace(content, `storageDir: "data"`, `storageDir: "`+escapeBackslashes(dir)+`"`, 1)

	path := filepath.Join(dir, "config.yaml")
	// #nosec G703 -- path is t.TempDir()/config.yaml (test-controlled); content
	// is the repo's own example file, not external input.
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("config.example.yaml must parse+validate: %v", err)
	}
	if !cfg.Target.GitHub.Enabled {
		t.Fatalf("example expected to enable github target")
	}
	// The B2 section is present but disabled by default; confirm it unmarshalled.
	if cfg.Target.B2.BucketName == "" {
		t.Fatalf("expected B2 section to unmarshal a bucketName")
	}
}

// TestConfigExampleB2Enabled flips the example's B2 target on to confirm the
// example's B2 fields are sufficient to pass validation.
func TestConfigExampleB2Enabled(t *testing.T) {
	examplePath, err := filepath.Abs(filepath.Join("..", "..", "config.example.yaml"))
	if err != nil {
		t.Fatalf("resolve example path: %v", err)
	}
	raw, err := os.ReadFile(examplePath) // #nosec G304 -- fixed test path
	if err != nil {
		t.Fatalf("read example: %v", err)
	}

	t.Setenv("GITHUB_TOKEN", "dummy-token")
	t.Setenv("B2_KEY_ID", "dummy-key")
	t.Setenv("B2_APPLICATION_KEY_BASE64", "ZHVtbXktc2VjcmV0") // base64("dummy-secret")

	dir := t.TempDir()
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	content = strings.Replace(content, `provider: "openai"`, `provider: "mock"`, 1)
	content = strings.Replace(content, `storageDir: "data"`, `storageDir: "`+escapeBackslashes(dir)+`"`, 1)
	// Enable the B2 target (its block sets `enabled: false` by default).
	content = strings.Replace(content, "  b2:\n    enabled: false", "  b2:\n    enabled: true", 1)

	path := filepath.Join(dir, "config.yaml")
	// #nosec G703 -- path is t.TempDir()/config.yaml (test-controlled); content
	// is the repo's own example file, not external input.
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("example with B2 enabled must validate: %v", err)
	}
	if !cfg.Target.B2.Enabled {
		t.Fatalf("expected B2 target enabled")
	}
}
