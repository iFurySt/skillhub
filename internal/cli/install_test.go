package cli

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ifuryst/skillhub/internal/domain"
)

func TestInstallerInstallAndUpgrade(t *testing.T) {
	installDir := t.TempDir()
	const authToken = "secret-token"

	zipV1 := createZip(t, map[string]string{"README.md": "v1"})
	zipV2 := createZip(t, map[string]string{"README.md": "v2"})
	sumV1 := sha256File(t, zipV1)
	sumV2 := sha256File(t, zipV2)

	var baseURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+authToken {
			http.Error(w, "missing auth", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/skills/prompt-wizard":
			_ = json.NewEncoder(w).Encode(domain.Skill{
				Name:              "Prompt Wizard",
				Label:             "提示词向导",
				Slug:              "prompt-wizard",
				Version:           "1.0.0",
				PackageURL:        baseURL + "/artifacts/v1.zip",
				ChecksumSHA256:    sumV1,
				UpdateManifestURL: baseURL + "/manifest.json",
				Mode:              "generic",
				Tags:              []string{"ai", "prompt"},
			})
		case "/api/v1/skills":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []domain.Skill{{Slug: "prompt-wizard", Version: "1.0.0", Name: "Prompt Wizard", Mode: "generic"}},
			})
		case "/artifacts/v1.zip":
			http.ServeFile(w, r, zipV1)
		case "/artifacts/v2.zip":
			http.ServeFile(w, r, zipV2)
		case "/manifest.json":
			_ = json.NewEncoder(w).Encode(domain.SkillManifest{
				Slug:           "prompt-wizard",
				Version:        "1.1.0",
				PackageURL:     baseURL + "/artifacts/v2.zip",
				ChecksumSHA256: sumV2,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	baseURL = server.URL

	installer := NewInstaller(server.URL, installDir, authToken)
	item, err := installer.Install(context.Background(), "prompt-wizard", "generic")
	if err != nil {
		t.Fatal(err)
	}
	if item.Version != "1.0.0" {
		t.Fatalf("unexpected install version: %s", item.Version)
	}
	listed, err := installer.List("generic", []string{"prompt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].Slug != "prompt-wizard" {
		t.Fatalf("unexpected filtered list result: %+v", listed)
	}

	updated, err := installer.Upgrade(context.Background(), "prompt-wizard", "generic")
	if err != nil {
		t.Fatal(err)
	}
	if len(updated) != 1 || updated[0].Version != "1.1.0" {
		t.Fatalf("unexpected upgrade result: %+v", updated)
	}

	lock, err := LoadLockfile(installDir)
	if err != nil {
		t.Fatal(err)
	}
	if lock.Skills["prompt-wizard"].Version != "1.1.0" {
		t.Fatalf("unexpected lockfile version: %+v", lock.Skills["prompt-wizard"])
	}
}

func createZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "skill.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func sha256File(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
