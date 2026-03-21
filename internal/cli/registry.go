package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type RegistryEntry struct {
	Name       string `json:"name"`
	APIBaseURL string `json:"api_base_url"`
	Token      string `json:"token,omitempty"`
}

type RegistryConfig struct {
	Current    string                   `json:"current,omitempty"`
	Registries map[string]RegistryEntry `json:"registries"`
}

type RegistryResolver struct {
	ExplicitBaseURL string
	RegistryName    string
	ConfigPath      string
}

type ResolvedRegistry struct {
	Name       string
	APIBaseURL string
	Token      string
}

func (r ResolvedRegistry) HasAuth() bool {
	return strings.TrimSpace(r.Token) != ""
}

func LoadRegistryConfig(path string) (RegistryConfig, error) {
	if strings.TrimSpace(path) == "" {
		path = defaultRegistryConfigPath()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return RegistryConfig{Registries: map[string]RegistryEntry{}}, nil
		}
		return RegistryConfig{}, err
	}
	var cfg RegistryConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return RegistryConfig{}, err
	}
	if cfg.Registries == nil {
		cfg.Registries = map[string]RegistryEntry{}
	}
	return cfg, nil
}

func SaveRegistryConfig(path string, cfg RegistryConfig) error {
	if strings.TrimSpace(path) == "" {
		path = defaultRegistryConfigPath()
	}
	if cfg.Registries == nil {
		cfg.Registries = map[string]RegistryEntry{}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

func defaultRegistryConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ".skillhub/registries.json"
	}
	return filepath.Join(home, ".skillhub", "registries.json")
}

func NormalizeRegistryName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func NormalizeAPIBaseURL(value string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return "", err
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid api base URL: %s", value)
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), nil
}

func UpsertRegistry(path, name, apiBaseURL string, makeDefault bool) (RegistryEntry, error) {
	name = NormalizeRegistryName(name)
	if name == "" {
		return RegistryEntry{}, errors.New("registry name is required")
	}
	apiBaseURL, err := NormalizeAPIBaseURL(apiBaseURL)
	if err != nil {
		return RegistryEntry{}, err
	}
	cfg, err := LoadRegistryConfig(path)
	if err != nil {
		return RegistryEntry{}, err
	}
	entry := cfg.Registries[name]
	entry.Name = name
	entry.APIBaseURL = apiBaseURL
	cfg.Registries[name] = entry
	if makeDefault || cfg.Current == "" {
		cfg.Current = name
	}
	if err := SaveRegistryConfig(path, cfg); err != nil {
		return RegistryEntry{}, err
	}
	return entry, nil
}

func SetCurrentRegistry(path, name string) error {
	name = NormalizeRegistryName(name)
	cfg, err := LoadRegistryConfig(path)
	if err != nil {
		return err
	}
	if _, ok := cfg.Registries[name]; !ok {
		return fmt.Errorf("registry not found: %s", name)
	}
	cfg.Current = name
	return SaveRegistryConfig(path, cfg)
}

func RemoveRegistry(path, name string) error {
	name = NormalizeRegistryName(name)
	cfg, err := LoadRegistryConfig(path)
	if err != nil {
		return err
	}
	if _, ok := cfg.Registries[name]; !ok {
		return fmt.Errorf("registry not found: %s", name)
	}
	delete(cfg.Registries, name)
	if cfg.Current == name {
		cfg.Current = ""
	}
	return SaveRegistryConfig(path, cfg)
}

func SaveRegistryToken(path, name, token string) error {
	name = NormalizeRegistryName(name)
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("token is required")
	}
	cfg, err := LoadRegistryConfig(path)
	if err != nil {
		return err
	}
	entry, ok := cfg.Registries[name]
	if !ok {
		return fmt.Errorf("registry not found: %s", name)
	}
	entry.Token = token
	cfg.Registries[name] = entry
	return SaveRegistryConfig(path, cfg)
}

func ClearRegistryToken(path, name string) error {
	name = NormalizeRegistryName(name)
	cfg, err := LoadRegistryConfig(path)
	if err != nil {
		return err
	}
	entry, ok := cfg.Registries[name]
	if !ok {
		return fmt.Errorf("registry not found: %s", name)
	}
	entry.Token = ""
	cfg.Registries[name] = entry
	return SaveRegistryConfig(path, cfg)
}

func ListRegistries(path string) ([]RegistryEntry, string, error) {
	cfg, err := LoadRegistryConfig(path)
	if err != nil {
		return nil, "", err
	}
	items := make([]RegistryEntry, 0, len(cfg.Registries))
	for _, item := range cfg.Registries {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items, cfg.Current, nil
}

func (r RegistryResolver) Resolve() (ResolvedRegistry, error) {
	cfg, err := LoadRegistryConfig(r.ConfigPath)
	if err != nil {
		return ResolvedRegistry{}, err
	}
	name := NormalizeRegistryName(r.RegistryName)
	if name != "" {
		entry, ok := cfg.Registries[name]
		if !ok {
			return ResolvedRegistry{}, fmt.Errorf("registry not found: %s", name)
		}
		return ResolvedRegistry{
			Name:       entry.Name,
			APIBaseURL: entry.APIBaseURL,
			Token:      entry.Token,
		}, nil
	}

	if explicit := strings.TrimSpace(r.ExplicitBaseURL); explicit != "" {
		baseURL, err := NormalizeAPIBaseURL(explicit)
		if err != nil {
			return ResolvedRegistry{}, err
		}
		return ResolvedRegistry{APIBaseURL: baseURL}, nil
	}

	if name == "" {
		name = NormalizeRegistryName(cfg.Current)
	}
	if name == "" {
		return ResolvedRegistry{}, errors.New("no registry selected; use --api-base-url or configure a registry")
	}
	entry, ok := cfg.Registries[name]
	if !ok {
		return ResolvedRegistry{}, fmt.Errorf("registry not found: %s", name)
	}
	return ResolvedRegistry{
		Name:       entry.Name,
		APIBaseURL: entry.APIBaseURL,
		Token:      entry.Token,
	}, nil
}
