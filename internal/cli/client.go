package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ifuryst/skillhub/internal/domain"
)

type APIClient struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func NewAPIClient(baseURL, token string) *APIClient {
	return &APIClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   strings.TrimSpace(token),
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *APIClient) SearchSkills(ctx context.Context, query string, tags []string) ([]domain.Skill, error) {
	endpoint := c.baseURL + "/api/v1/skills"
	values := url.Values{}
	if query != "" {
		values.Set("query", query)
	}
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag != "" {
			values.Add("tag", tag)
		}
	}
	if encoded := values.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}
	var response struct {
		Items []domain.Skill `json:"items"`
	}
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &response); err != nil {
		return nil, err
	}
	return response.Items, nil
}

func (c *APIClient) GetSkill(ctx context.Context, slug string) (domain.Skill, error) {
	var skill domain.Skill
	err := c.doJSON(ctx, http.MethodGet, c.baseURL+"/api/v1/skills/"+url.PathEscape(slug), nil, &skill)
	return skill, err
}

func (c *APIClient) GetManifest(ctx context.Context, slug string) (domain.SkillManifest, error) {
	var manifest domain.SkillManifest
	err := c.doJSON(ctx, http.MethodGet, c.baseURL+"/api/v1/skills/"+url.PathEscape(slug)+"/manifest", nil, &manifest)
	return manifest, err
}

func (c *APIClient) doJSON(ctx context.Context, method, endpoint string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("api request failed: %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
