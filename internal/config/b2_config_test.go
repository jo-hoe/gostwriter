package config

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeConfig writes a config file into a temp dir and returns its path. The
// storage dir is set to the temp dir so Load's MkdirAll succeeds.
func writeB2Config(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	full := `
server:
  storageDir: "` + escapeBackslashes(dir) + `"
llm:
  provider: "mock"
target:
` + body
	if err := os.WriteFile(path, []byte(full), 0o600); err != nil {
		t.Fatalf("write cfg: %v", err)
	}
	return path
}

func TestLoad_B2Target_DefaultsAndValidation(t *testing.T) {
	t.Setenv("B2_KEY_ID", "key-abc")
	t.Setenv("B2_APPLICATION_KEY", "app-secret")

	path := writeB2Config(t, `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    basePath: "inbox"
    filenameTemplate: "{{ .JobID }}.md"
    archive:
      enabled: true
    auth:
      keyId: "${B2_KEY_ID}"
      applicationKey: "${B2_APPLICATION_KEY}"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	b := cfg.Target.B2
	if !b.Enabled || b.BucketName != "letters" || b.Region != "us-west-004" {
		t.Fatalf("b2 core fields not parsed: %+v", b)
	}
	// basePath normalized with trailing slash.
	if b.BasePath != "inbox/" {
		t.Fatalf("basePath not normalized: %q", b.BasePath)
	}
	// namingStrategy defaults to template.
	if b.NamingStrategy != "template" {
		t.Fatalf("namingStrategy default = %q", b.NamingStrategy)
	}
	// archive.path defaults to basePath and linkInFrontmatter defaults true.
	if b.Archive.Path != "inbox/" {
		t.Fatalf("archive.path default = %q", b.Archive.Path)
	}
	if b.Archive.LinkInFrontmatter == nil || !*b.Archive.LinkInFrontmatter {
		t.Fatalf("archive.linkInFrontmatter should default to true")
	}
	if b.Auth.KeyID != "key-abc" || b.Auth.ApplicationKey != "app-secret" {
		t.Fatalf("auth env expansion failed: %+v", b.Auth)
	}
}

func TestLoad_B2OnlyTarget_Allowed(t *testing.T) {
	// No GitHub target enabled; B2 alone satisfies "at least one target".
	path := writeB2Config(t, `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    filenameTemplate: "{{ .JobID }}.md"
    auth:
      keyId: "k"
      applicationKey: "s"
`)
	if _, err := Load(path); err != nil {
		t.Fatalf("B2-only config should be valid: %v", err)
	}
}

func TestLoad_B2MissingRequiredFields(t *testing.T) {
	cases := []struct {
		name, body, wantSubstr string
	}{
		{
			name: "no bucket",
			body: `  b2:
    enabled: true
    region: "us-west-004"
    filenameTemplate: "{{ .JobID }}.md"
    auth:
      keyId: "k"
      applicationKey: "s"
`,
			wantSubstr: "bucketName",
		},
		{
			name: "no region",
			body: `  b2:
    enabled: true
    bucketName: "letters"
    filenameTemplate: "{{ .JobID }}.md"
    auth:
      keyId: "k"
      applicationKey: "s"
`,
			wantSubstr: "region",
		},
		{
			name: "no credentials",
			body: `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    filenameTemplate: "{{ .JobID }}.md"
`,
			wantSubstr: "keyId",
		},
		{
			name: "template strategy without filenameTemplate",
			body: `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    auth:
      keyId: "k"
      applicationKey: "s"
`,
			wantSubstr: "filenameTemplate",
		},
		{
			name: "invalid naming strategy",
			body: `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    namingStrategy: "bogus"
    filenameTemplate: "{{ .JobID }}.md"
    auth:
      keyId: "k"
      applicationKey: "s"
`,
			wantSubstr: "namingStrategy",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := writeB2Config(t, c.body)
			_, err := Load(path)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", c.wantSubstr)
			}
			if !strings.Contains(err.Error(), c.wantSubstr) {
				t.Fatalf("error %q does not contain %q", err.Error(), c.wantSubstr)
			}
		})
	}
}

func TestLoad_B2AINamingAllowsMissingTemplate(t *testing.T) {
	path := writeB2Config(t, `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    namingStrategy: "ai"
    auth:
      keyId: "k"
      applicationKey: "s"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("ai strategy without filenameTemplate should be valid: %v", err)
	}
	if cfg.Target.B2.NamingStrategy != "ai" {
		t.Fatalf("namingStrategy = %q", cfg.Target.B2.NamingStrategy)
	}
}

func TestLoad_B2ApplicationKeyBase64Decoded(t *testing.T) {
	// base64("awk$ward=key/with+signs") decoded into the plaintext key.
	raw := "awk$ward=key/with+signs"
	enc := base64.StdEncoding.EncodeToString([]byte(raw))
	path := writeB2Config(t, `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    filenameTemplate: "{{ .JobID }}.md"
    auth:
      keyId: "k"
      applicationKeyBase64: "`+enc+`"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.Target.B2.Auth.ApplicationKey; got != raw {
		t.Fatalf("decoded application key = %q want %q", got, raw)
	}
}

func TestLoad_B2ApplicationKeyBase64Invalid(t *testing.T) {
	path := writeB2Config(t, `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    filenameTemplate: "{{ .JobID }}.md"
    auth:
      keyId: "k"
      applicationKeyBase64: "not!valid!base64"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for invalid base64 application key")
	}
	if !strings.Contains(err.Error(), "base64") {
		t.Fatalf("error %q does not mention base64", err.Error())
	}
}

func TestLoad_B2ApplicationKeyBothFormsRejected(t *testing.T) {
	path := writeB2Config(t, `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    filenameTemplate: "{{ .JobID }}.md"
    auth:
      keyId: "k"
      applicationKey: "plain"
      applicationKeyBase64: "cGxhaW4="
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error when both applicationKey and applicationKeyBase64 are set")
	}
	if !strings.Contains(err.Error(), "only one") {
		t.Fatalf("error %q should explain the fields are mutually exclusive", err.Error())
	}
}

func TestLoad_B2KeyIDBase64Decoded(t *testing.T) {
	rawKey := "005abc+key/id=="
	rawApp := "K005app+secret/val=="
	encKey := base64.StdEncoding.EncodeToString([]byte(rawKey))
	encApp := base64.StdEncoding.EncodeToString([]byte(rawApp))
	path := writeB2Config(t, `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    filenameTemplate: "{{ .JobID }}.md"
    auth:
      keyIdBase64: "`+encKey+`"
      applicationKeyBase64: "`+encApp+`"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.Target.B2.Auth.KeyID; got != rawKey {
		t.Fatalf("decoded keyId = %q want %q", got, rawKey)
	}
	if got := cfg.Target.B2.Auth.ApplicationKey; got != rawApp {
		t.Fatalf("decoded applicationKey = %q want %q", got, rawApp)
	}
}

// TestLoad_B2SharedSecretEnvExpansion mirrors what the Helm chart renders when
// the shared B2 Secret is enabled: the config carries ${B2_*_BASE64} refs that
// os.ExpandEnv fills from the envFrom-mounted Secret, then the loader decodes
// the base64 into the plaintext credentials.
func TestLoad_B2SharedSecretEnvExpansion(t *testing.T) {
	rawKey := "005keyid"
	rawApp := "appkey+with/awkward=="
	t.Setenv("B2_KEY_ID_BASE64", base64.StdEncoding.EncodeToString([]byte(rawKey)))
	t.Setenv("B2_APPLICATION_KEY_BASE64", base64.StdEncoding.EncodeToString([]byte(rawApp)))
	path := writeB2Config(t, `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    filenameTemplate: "{{ .JobID }}.md"
    auth:
      keyIdBase64: "${B2_KEY_ID_BASE64}"
      applicationKeyBase64: "${B2_APPLICATION_KEY_BASE64}"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Target.B2.Auth.KeyID != rawKey || cfg.Target.B2.Auth.ApplicationKey != rawApp {
		t.Fatalf("env-expanded base64 creds not decoded: keyId=%q app=%q", cfg.Target.B2.Auth.KeyID, cfg.Target.B2.Auth.ApplicationKey)
	}
}

func TestLoad_B2KeyIDBothFormsRejected(t *testing.T) {
	path := writeB2Config(t, `  b2:
    enabled: true
    bucketName: "letters"
    region: "us-west-004"
    filenameTemplate: "{{ .JobID }}.md"
    auth:
      keyId: "plain"
      keyIdBase64: "cGxhaW4="
      applicationKey: "s"
`)
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error when both keyId and keyIdBase64 are set")
	}
	if !strings.Contains(err.Error(), "only one") {
		t.Fatalf("error %q should explain keyId fields are mutually exclusive", err.Error())
	}
}
