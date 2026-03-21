package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFromEnvFile(t *testing.T) {
	_ = os.Unsetenv("SKILLHUB_DB_DRIVER")
	_ = os.Unsetenv("SKILLHUB_DB_DSN")

	dir := t.TempDir()
	oldwd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldwd) })

	content := []byte("SKILLHUB_DB_DRIVER=mysql\nSKILLHUB_DB_DSN=root:pass@tcp(localhost:3306)/skillhub\n")
	if err := os.WriteFile(filepath.Join(dir, ".env"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBDriver != "mysql" {
		t.Fatalf("unexpected driver: %s", cfg.DBDriver)
	}
}

func TestLoadRedisSentinelConfig(t *testing.T) {
	t.Setenv("SKILLHUB_DB_DRIVER", "postgres")
	t.Setenv("SKILLHUB_DB_DSN", "postgres://localhost/db")
	t.Setenv("SKILLHUB_REDIS_ENABLED", "true")
	t.Setenv("SKILLHUB_REDIS_MODE", "sentinel")
	t.Setenv("SKILLHUB_REDIS_ADDRS", "127.0.0.1:26379,127.0.0.1:26380")
	t.Setenv("SKILLHUB_REDIS_MASTER_NAME", "mymaster")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RedisMode != "sentinel" {
		t.Fatalf("unexpected redis mode: %s", cfg.RedisMode)
	}
	if len(cfg.RedisAddrs) != 2 {
		t.Fatalf("unexpected redis addrs: %+v", cfg.RedisAddrs)
	}
}

func TestLoadAuthConfig(t *testing.T) {
	t.Setenv("SKILLHUB_DB_DRIVER", "postgres")
	t.Setenv("SKILLHUB_DB_DSN", "postgres://localhost/db")
	t.Setenv("SKILLHUB_AUTH_ENABLED", "true")
	t.Setenv("SKILLHUB_AUTH_READ_TOKENS", "read-a,read-b")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AuthEnabled {
		t.Fatal("expected auth enabled")
	}
	if len(cfg.AuthReadTokens) != 2 {
		t.Fatalf("unexpected read tokens: %+v", cfg.AuthReadTokens)
	}
	if len(cfg.AuthWriteTokens) != 2 {
		t.Fatalf("expected write tokens fallback: %+v", cfg.AuthWriteTokens)
	}
}
