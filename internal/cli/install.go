package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ifuryst/skillhub/internal/archive"
	"github.com/ifuryst/skillhub/internal/domain"
)

type Installer struct {
	apiClient   *APIClient
	httpClient  *http.Client
	installRoot string
	registryURL string
	token       string
}

func NewInstaller(apiBaseURL, installRoot, token string) *Installer {
	apiBaseURL = strings.TrimRight(strings.TrimSpace(apiBaseURL), "/")
	return &Installer{
		apiClient: NewAPIClient(apiBaseURL, token),
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
		installRoot: installRoot,
		registryURL: apiBaseURL,
		token:       strings.TrimSpace(token),
	}
}

func (i *Installer) Search(ctx context.Context, query string, tags []string) ([]domain.Skill, error) {
	return i.apiClient.SearchSkills(ctx, query, tags)
}

func (i *Installer) Install(ctx context.Context, slug, mode string) (InstalledSkill, error) {
	skill, err := i.apiClient.GetSkill(ctx, slug)
	if err != nil {
		return InstalledSkill{}, err
	}
	if mode != "" {
		skill.Mode = mode
	}

	targetDir := filepath.Join(i.resolveInstallRoot(skill.Mode), skill.Slug)
	if err := os.MkdirAll(filepath.Dir(targetDir), 0o755); err != nil {
		return InstalledSkill{}, err
	}

	tempZip, checksum, err := i.downloadPackage(ctx, skill.PackageURL)
	if err != nil {
		return InstalledSkill{}, err
	}
	defer os.Remove(tempZip)

	if skill.ChecksumSHA256 != "" && !strings.EqualFold(skill.ChecksumSHA256, checksum) {
		return InstalledSkill{}, fmt.Errorf("checksum mismatch for %s", skill.Slug)
	}

	if err := os.RemoveAll(targetDir); err != nil {
		return InstalledSkill{}, err
	}
	if err := archive.ExtractZip(tempZip, targetDir); err != nil {
		return InstalledSkill{}, err
	}
	if err := i.ensureConfig(targetDir, skill); err != nil {
		return InstalledSkill{}, err
	}

	lockfile, err := LoadLockfile(i.resolveInstallRoot(skill.Mode))
	if err != nil {
		return InstalledSkill{}, err
	}
	installed := InstalledSkill{
		Name:              skill.Name,
		Label:             skill.Label,
		Slug:              skill.Slug,
		Version:           skill.Version,
		Mode:              skill.Mode,
		Tags:              append([]string(nil), skill.Tags...),
		PackageURL:        skill.PackageURL,
		UpdateManifestURL: skill.UpdateManifestURL,
		InstallDir:        targetDir,
		InstalledAt:       time.Now().UTC(),
	}
	lockfile.Skills[skill.Slug] = installed
	if err := SaveLockfile(i.resolveInstallRoot(skill.Mode), lockfile); err != nil {
		return InstalledSkill{}, err
	}
	return installed, nil
}

func (i *Installer) Upgrade(ctx context.Context, slug, mode string) ([]InstalledSkill, error) {
	root := i.resolveInstallRoot(mode)
	lockfile, err := LoadLockfile(root)
	if err != nil {
		return nil, err
	}

	var targets []InstalledSkill
	if slug != "" {
		item, ok := lockfile.Skills[slug]
		if !ok {
			return nil, fmt.Errorf("skill not found in lockfile: %s", slug)
		}
		targets = append(targets, item)
	} else {
		for _, item := range lockfile.Skills {
			targets = append(targets, item)
		}
	}

	updated := make([]InstalledSkill, 0, len(targets))
	for _, item := range targets {
		configPath := filepath.Join(item.InstallDir, "config.json")
		configData, err := os.ReadFile(configPath)
		if err != nil {
			return nil, err
		}
		var cfg struct {
			UpdateURL string `json:"update_url"`
		}
		if err := json.Unmarshal(configData, &cfg); err != nil {
			return nil, err
		}
		manifest, err := i.fetchManifest(ctx, cfg.UpdateURL)
		if err != nil {
			return nil, err
		}
		if manifest.Version == "" || manifest.PackageURL == "" || manifest.Version == item.Version {
			updated = append(updated, item)
			continue
		}
		skill := domain.Skill{
			Name:              item.Name,
			Slug:              item.Slug,
			Version:           manifest.Version,
			Mode:              item.Mode,
			PackageURL:        manifest.PackageURL,
			ChecksumSHA256:    manifest.ChecksumSHA256,
			UpdateManifestURL: cfg.UpdateURL,
		}
		tempZip, checksum, err := i.downloadPackage(ctx, manifest.PackageURL)
		if err != nil {
			return nil, err
		}
		if manifest.ChecksumSHA256 != "" && !strings.EqualFold(manifest.ChecksumSHA256, checksum) {
			_ = os.Remove(tempZip)
			return nil, fmt.Errorf("checksum mismatch for %s", item.Slug)
		}
		if err := os.RemoveAll(item.InstallDir); err != nil {
			_ = os.Remove(tempZip)
			return nil, err
		}
		if err := archive.ExtractZip(tempZip, item.InstallDir); err != nil {
			_ = os.Remove(tempZip)
			return nil, err
		}
		_ = os.Remove(tempZip)
		if err := i.ensureConfig(item.InstallDir, skill); err != nil {
			return nil, err
		}
		item.Version = manifest.Version
		item.PackageURL = manifest.PackageURL
		item.UpdateManifestURL = cfg.UpdateURL
		lockfile.Skills[item.Slug] = item
		updated = append(updated, item)
	}

	if err := SaveLockfile(root, lockfile); err != nil {
		return nil, err
	}
	return updated, nil
}

func (i *Installer) List(mode string, tags []string) ([]InstalledSkill, error) {
	lockfile, err := LoadLockfile(i.resolveInstallRoot(mode))
	if err != nil {
		return nil, err
	}
	items := make([]InstalledSkill, 0, len(lockfile.Skills))
	tags = normalizeInstalledTags(tags)
	for _, item := range lockfile.Skills {
		if !installedSkillMatchesTags(item, tags) {
			continue
		}
		items = append(items, item)
	}
	return items, nil
}

func (i *Installer) fetchManifest(ctx context.Context, manifestURL string) (domain.SkillManifest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return domain.SkillManifest{}, err
	}
	i.attachRegistryAuth(req)
	resp, err := i.httpClient.Do(req)
	if err != nil {
		return domain.SkillManifest{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return domain.SkillManifest{}, fmt.Errorf("manifest request failed: %s", resp.Status)
	}
	var manifest domain.SkillManifest
	if err := json.NewDecoder(resp.Body).Decode(&manifest); err != nil {
		return domain.SkillManifest{}, err
	}
	return manifest, nil
}

func (i *Installer) ensureConfig(targetDir string, skill domain.Skill) error {
	configPath := filepath.Join(targetDir, "config.json")
	payload := map[string]any{
		"name":       skill.Name,
		"label":      skill.Label,
		"slug":       skill.Slug,
		"version":    skill.Version,
		"mode":       skill.Mode,
		"tags":       skill.Tags,
		"update_url": skill.UpdateManifestURL,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath, append(data, '\n'), 0o644)
}

func (i *Installer) downloadPackage(ctx context.Context, packageURL string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, packageURL, nil)
	if err != nil {
		return "", "", err
	}
	i.attachRegistryAuth(req)
	resp, err := i.httpClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", "", fmt.Errorf("package request failed: %s", resp.Status)
	}
	file, err := os.CreateTemp("", "skillhub-*.zip")
	if err != nil {
		return "", "", err
	}
	defer file.Close()
	hasher := sha256.New()
	writer := io.MultiWriter(file, hasher)
	if _, err := io.Copy(writer, resp.Body); err != nil {
		return "", "", err
	}
	return file.Name(), hex.EncodeToString(hasher.Sum(nil)), nil
}

func (i *Installer) resolveInstallRoot(mode string) string {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "openclaw" {
		if root := strings.TrimSpace(os.Getenv("OPENCLAW_SKILLS_DIR")); root != "" {
			return root
		}
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".openclaw", "skills")
	}
	return i.installRoot
}

type SelfUpgradeManifest struct {
	Version   string `json:"version"`
	BinaryURL string `json:"binary_url"`
	Checksum  string `json:"checksum_sha256"`
	NotesURL  string `json:"notes_url"`
}

func SelfUpgrade(ctx context.Context, manifestURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("self-upgrade manifest request failed: %s", resp.Status)
	}
	var manifest SelfUpgradeManifest
	if err := json.NewDecoder(resp.Body).Decode(&manifest); err != nil {
		return "", err
	}
	if manifest.BinaryURL == "" {
		return "", fmt.Errorf("self-upgrade manifest missing binary_url")
	}

	binaryReq, err := http.NewRequestWithContext(ctx, http.MethodGet, manifest.BinaryURL, nil)
	if err != nil {
		return "", err
	}
	binaryResp, err := http.DefaultClient.Do(binaryReq)
	if err != nil {
		return "", err
	}
	defer binaryResp.Body.Close()
	if binaryResp.StatusCode >= 400 {
		return "", fmt.Errorf("self-upgrade binary request failed: %s", binaryResp.Status)
	}

	executablePath, err := os.Executable()
	if err != nil {
		return "", err
	}
	tempFile := executablePath + ".tmp"
	out, err := os.OpenFile(tempFile, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return "", err
	}
	hasher := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, hasher), binaryResp.Body); err != nil {
		_ = out.Close()
		return "", err
	}
	_ = out.Close()
	checksum := hex.EncodeToString(hasher.Sum(nil))
	if manifest.Checksum != "" && !strings.EqualFold(manifest.Checksum, checksum) {
		return "", fmt.Errorf("self-upgrade checksum mismatch")
	}
	if err := os.Rename(tempFile, executablePath); err != nil {
		return "", err
	}
	return manifest.Version, nil
}

func ResolveURL(baseURL, rel string) string {
	if rel == "" {
		return ""
	}
	parsed, err := url.Parse(rel)
	if err == nil && parsed.IsAbs() {
		return rel
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return rel
	}
	joined := base.ResolveReference(&url.URL{Path: rel})
	return joined.String()
}

func (i *Installer) attachRegistryAuth(req *http.Request) {
	if strings.TrimSpace(i.token) == "" {
		return
	}
	if !sameHost(i.registryURL, req.URL.String()) {
		return
	}
	req.Header.Set("Authorization", "Bearer "+i.token)
}

func sameHost(left, right string) bool {
	leftURL, err := url.Parse(left)
	if err != nil {
		return false
	}
	rightURL, err := url.Parse(right)
	if err != nil {
		return false
	}
	return strings.EqualFold(leftURL.Host, rightURL.Host) && strings.EqualFold(leftURL.Scheme, rightURL.Scheme)
}

func normalizeInstalledTags(tags []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out
}

func installedSkillMatchesTags(item InstalledSkill, tags []string) bool {
	if len(tags) == 0 {
		return true
	}
	current := map[string]struct{}{}
	for _, tag := range item.Tags {
		current[strings.ToLower(strings.TrimSpace(tag))] = struct{}{}
	}
	for _, tag := range tags {
		if _, ok := current[tag]; !ok {
			return false
		}
	}
	return true
}
