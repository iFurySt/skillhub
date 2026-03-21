package config

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr         string
	LogLevel         string
	DBDriver         string
	DBDSN            string
	CLIAPIBaseURL    string
	CLIRegistry      string
	RedisEnabled     bool
	RedisMode        string
	RedisAddrs       []string
	RedisMaster      string
	RedisUsername    string
	RedisPassword    string
	RedisDB          int
	RedisKeyPrefix   string
	RedisTTLSeconds  int
	PublicBaseURL    string
	StorageEnabled   bool
	StorageEndpoint  string
	StorageRegion    string
	StorageBucket    string
	StorageAccessKey string
	StorageSecretKey string
	StorageUseSSL    bool
	AuthEnabled      bool
	AuthReadTokens   []string
	AuthWriteTokens  []string
}

func Load() (Config, error) {
	_ = godotenv.Load(".env")
	_ = godotenv.Load("env")

	cfg := Config{
		HTTPAddr:         getEnv("SKILLHUB_HTTP_ADDR", ":8080"),
		LogLevel:         getEnv("SKILLHUB_LOG_LEVEL", "info"),
		DBDriver:         strings.ToLower(getEnv("SKILLHUB_DB_DRIVER", "")),
		DBDSN:            getEnv("SKILLHUB_DB_DSN", ""),
		CLIAPIBaseURL:    getEnv("SKILLHUB_CLI_API_BASE_URL", "http://127.0.0.1:8080"),
		CLIRegistry:      strings.TrimSpace(getEnv("SKILLHUB_CLI_REGISTRY", "")),
		RedisEnabled:     getEnvBool("SKILLHUB_REDIS_ENABLED", false),
		RedisMode:        strings.ToLower(getEnv("SKILLHUB_REDIS_MODE", "single")),
		RedisAddrs:       splitCSV(getEnv("SKILLHUB_REDIS_ADDRS", "127.0.0.1:6379")),
		RedisMaster:      getEnv("SKILLHUB_REDIS_MASTER_NAME", ""),
		RedisUsername:    getEnv("SKILLHUB_REDIS_USERNAME", ""),
		RedisPassword:    getEnv("SKILLHUB_REDIS_PASSWORD", ""),
		RedisDB:          getEnvInt("SKILLHUB_REDIS_DB", 0),
		RedisKeyPrefix:   getEnv("SKILLHUB_REDIS_KEY_PREFIX", "skillhub:"),
		RedisTTLSeconds:  getEnvInt("SKILLHUB_REDIS_TTL_SECONDS", 120),
		PublicBaseURL:    strings.TrimRight(getEnv("SKILLHUB_PUBLIC_BASE_URL", "http://127.0.0.1:8080"), "/"),
		StorageEnabled:   getEnvBool("SKILLHUB_STORAGE_ENABLED", false),
		StorageEndpoint:  getEnv("SKILLHUB_STORAGE_ENDPOINT", ""),
		StorageRegion:    getEnv("SKILLHUB_STORAGE_REGION", "us-east-1"),
		StorageBucket:    getEnv("SKILLHUB_STORAGE_BUCKET", "skillhub"),
		StorageAccessKey: getEnv("SKILLHUB_STORAGE_ACCESS_KEY", ""),
		StorageSecretKey: getEnv("SKILLHUB_STORAGE_SECRET_KEY", ""),
		StorageUseSSL:    getEnvBool("SKILLHUB_STORAGE_USE_SSL", false),
		AuthEnabled:      getEnvBool("SKILLHUB_AUTH_ENABLED", false),
		AuthReadTokens:   splitCSV(getEnv("SKILLHUB_AUTH_READ_TOKENS", "")),
		AuthWriteTokens:  splitCSV(getEnv("SKILLHUB_AUTH_WRITE_TOKENS", "")),
	}

	if cfg.DBDriver == "" {
		return Config{}, errors.New("SKILLHUB_DB_DRIVER is required")
	}
	if cfg.DBDSN == "" {
		return Config{}, errors.New("SKILLHUB_DB_DSN is required")
	}
	if cfg.DBDriver != "postgres" && cfg.DBDriver != "mysql" {
		return Config{}, errors.New("SKILLHUB_DB_DRIVER must be postgres or mysql")
	}
	if cfg.RedisEnabled {
		switch cfg.RedisMode {
		case "single", "sentinel", "cluster":
		default:
			return Config{}, errors.New("SKILLHUB_REDIS_MODE must be single, sentinel, or cluster")
		}
		if len(cfg.RedisAddrs) == 0 {
			return Config{}, errors.New("SKILLHUB_REDIS_ADDRS is required when redis is enabled")
		}
		if cfg.RedisMode == "sentinel" && cfg.RedisMaster == "" {
			return Config{}, errors.New("SKILLHUB_REDIS_MASTER_NAME is required for sentinel mode")
		}
	}
	if cfg.StorageEnabled {
		if cfg.StorageEndpoint == "" || cfg.StorageAccessKey == "" || cfg.StorageSecretKey == "" || cfg.StorageBucket == "" {
			return Config{}, errors.New("storage endpoint, bucket, access key, and secret key are required when storage is enabled")
		}
	}
	if cfg.AuthEnabled {
		if len(cfg.AuthReadTokens) == 0 && len(cfg.AuthWriteTokens) == 0 {
			return Config{}, errors.New("at least one of SKILLHUB_AUTH_READ_TOKENS or SKILLHUB_AUTH_WRITE_TOKENS is required when auth is enabled")
		}
		if len(cfg.AuthReadTokens) == 0 {
			cfg.AuthReadTokens = append([]string(nil), cfg.AuthWriteTokens...)
		}
		if len(cfg.AuthWriteTokens) == 0 {
			cfg.AuthWriteTokens = append([]string(nil), cfg.AuthReadTokens...)
		}
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch value {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	case "":
		return fallback
	default:
		return fallback
	}
}

func getEnvInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
