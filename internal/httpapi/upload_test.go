package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/ifuryst/skillhub/internal/cache"
	"github.com/ifuryst/skillhub/internal/domain"
	"github.com/ifuryst/skillhub/internal/service"
)

type memoryStorage struct {
	items map[string][]byte
}

func (m *memoryStorage) PutObject(_ context.Context, key string, body io.Reader, _ int64, _ string) error {
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	m.items[key] = data
	return nil
}

func (m *memoryStorage) GetObject(_ context.Context, key string) (io.ReadCloser, error) {
	data, ok := m.items[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (m *memoryStorage) Health(_ context.Context) error { return nil }
func (m *memoryStorage) Close() error                   { return nil }

func TestUploadSkillAndDownloadArchive(t *testing.T) {
	zipBytes := skillZip(t)
	storageStore := &memoryStorage{items: map[string][]byte{}}
	router, err := NewRouter(service.NewSkillService(
		&routerStore{items: map[string]domain.Skill{}},
		cache.NewNopCache(),
		storageStore,
		nil,
		"http://127.0.0.1:8080",
		time.Minute,
	), AuthConfig{})
	if err != nil {
		t.Fatal(err)
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("version", "1.0.0")
	part, err := writer.CreateFormFile("file", "prompt-wizard.zip")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(zipBytes)
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/skills/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("unexpected upload status: %d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/skills/prompt-wizard/archive", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected download status: %d body=%s", rec.Code, rec.Body.String())
	}
}

func skillZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	entry, err := writer.Create("SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = entry.Write([]byte(`---
name: prompt-wizard
label: 提示词向导
description: Generate prompts and use it when users need prompt drafting help.
---

# Prompt Wizard
`))
	_ = writer.Close()
	return buf.Bytes()
}
