package skillmeta

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	namePattern = regexp.MustCompile(`^[a-z0-9-]+$`)
	xmlPattern  = regexp.MustCompile(`<[^>]+>`)
)

type Metadata struct {
	Name        string `yaml:"name"`
	Label       string `yaml:"label"`
	Description string `yaml:"description"`
}

func ParseSkillZip(data []byte) (Metadata, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return Metadata{}, err
	}

	for _, file := range reader.File {
		if !strings.EqualFold(pathBase(file.Name), "SKILL.md") {
			continue
		}
		in, err := file.Open()
		if err != nil {
			return Metadata{}, err
		}
		content, err := io.ReadAll(in)
		_ = in.Close()
		if err != nil {
			return Metadata{}, err
		}
		return ParseSkillMarkdown(string(content))
	}

	return Metadata{}, errors.New("SKILL.md not found in zip")
}

func ParseSkillMarkdown(markdown string) (Metadata, error) {
	lines := strings.Split(markdown, "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return Metadata{}, errors.New("SKILL.md missing front matter")
	}

	end := -1
	for index := 1; index < len(lines); index++ {
		if strings.TrimSpace(lines[index]) == "---" {
			end = index
			break
		}
	}
	if end == -1 {
		return Metadata{}, errors.New("SKILL.md front matter is not closed")
	}

	var metadata Metadata
	if err := yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &metadata); err != nil {
		return Metadata{}, err
	}
	if err := Validate(metadata); err != nil {
		return Metadata{}, err
	}
	return metadata, nil
}

func Validate(metadata Metadata) error {
	metadata.Name = strings.TrimSpace(metadata.Name)
	metadata.Description = strings.TrimSpace(metadata.Description)
	metadata.Label = strings.TrimSpace(metadata.Label)

	if metadata.Name == "" {
		return errors.New("skill metadata name is required")
	}
	if len(metadata.Name) > 64 {
		return errors.New("skill metadata name must be at most 64 characters")
	}
	if !namePattern.MatchString(metadata.Name) {
		return errors.New("skill metadata name must contain only lowercase letters, numbers, and hyphens")
	}
	if xmlPattern.MatchString(metadata.Name) {
		return errors.New("skill metadata name cannot contain XML tags")
	}
	if strings.Contains(metadata.Name, "anthropic") || strings.Contains(metadata.Name, "claude") {
		return errors.New(`skill metadata name cannot contain reserved words "anthropic" or "claude"`)
	}
	if metadata.Description == "" {
		return errors.New("skill metadata description is required")
	}
	if len(metadata.Description) > 1024 {
		return errors.New("skill metadata description must be at most 1024 characters")
	}
	if xmlPattern.MatchString(metadata.Description) {
		return errors.New("skill metadata description cannot contain XML tags")
	}
	if metadata.Label != "" && xmlPattern.MatchString(metadata.Label) {
		return errors.New("skill metadata label cannot contain XML tags")
	}
	return nil
}

func pathBase(path string) string {
	parts := strings.Split(strings.ReplaceAll(path, "\\", "/"), "/")
	return parts[len(parts)-1]
}

func StorageObjectKey(slug, version string) string {
	return fmt.Sprintf("skills/%s/%s.zip", slug, version)
}
