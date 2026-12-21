package config

import (
	"net/url"
	"strings"
	"testing"

	"github.com/lib/pq"
)

func TestLoadConfigRequiresCredentials(t *testing.T) {
	for name, value := range map[string]string{
		"POSTGRES_PASSWORD":       "database-password",
		"LIVEKIT_API_KEY":         "voice-key",
		"LIVEKIT_API_SECRET":      "voice-secret",
		"S3_ACCESS_KEY":           "storage-key",
		"S3_SECRET_KEY":           "storage-secret",
		"AWS_ACCESS_KEY_ID":       "",
		"AWS_SECRET_ACCESS_KEY":   "",
		"ALLOWED_ORIGINS":         "http://localhost:3000",
		"API_TRUSTED_PROXY_CIDRS": "",
	} {
		t.Setenv(name, value)
	}

	for _, name := range []string{"POSTGRES_PASSWORD", "LIVEKIT_API_KEY", "LIVEKIT_API_SECRET", "S3_ACCESS_KEY", "S3_SECRET_KEY"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "")
			if _, err := LoadConfig(); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("expected a missing %s configuration error, got %v", name, err)
			}
		})
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AWSAccessKeyID != "storage-key" || cfg.AWSSecretAccessKey != "storage-secret" {
		t.Fatal("root S3 credential settings were not loaded")
	}

	t.Setenv("S3_ACCESS_KEY", "")
	t.Setenv("S3_SECRET_KEY", "")
	t.Setenv("AWS_ACCESS_KEY_ID", "legacy-storage-key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "legacy-storage-secret")
	cfg, err = LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AWSAccessKeyID != "legacy-storage-key" || cfg.AWSSecretAccessKey != "legacy-storage-secret" {
		t.Fatal("AWS credential settings were not loaded")
	}
}

func TestPostgresDSNEscapesCredentials(t *testing.T) {
	cfg := Config{
		DBHost: "/var/run/postgresql", DBPort: "5432", DBUser: "example user",
		DBPassword: `example password with ' \ @ : ? & =`, DBName: "example db", DBSSLMode: "disable",
	}
	dsn := cfg.PostgresDSN()
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid PostgreSQL connection URL")
	}
	values := parsed.Query()
	if values.Get("password") != cfg.DBPassword || values.Get("user") != cfg.DBUser || values.Get("host") != cfg.DBHost || values.Get("dbname") != cfg.DBName {
		t.Fatal("PostgreSQL connection parameters were altered during encoding")
	}
	if _, err := pq.NewConnector(dsn); err != nil {
		t.Fatal("PostgreSQL driver rejected the encoded connection URL")
	}
}
