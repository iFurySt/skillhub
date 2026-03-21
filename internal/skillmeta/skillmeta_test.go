package skillmeta

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestParseSkillMarkdown(t *testing.T) {
	meta, err := ParseSkillMarkdown(`---
name: prompt-wizard
label: 提示词向导
description: Generate prompts and use it when users need prompt drafting help.
---

# Prompt Wizard`)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Name != "prompt-wizard" || meta.Label != "提示词向导" {
		t.Fatalf("unexpected metadata: %+v", meta)
	}
}

func TestParseSkillZip(t *testing.T) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	entry, err := writer.Create("skill/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = entry.Write([]byte(`---
name: prompt-wizard
description: Generate prompts and use it when users need prompt drafting help.
---
`))
	_ = writer.Close()

	meta, err := ParseSkillZip(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if meta.Name != "prompt-wizard" {
		t.Fatalf("unexpected metadata: %+v", meta)
	}
}

func TestValidateRejectsReservedWords(t *testing.T) {
	err := Validate(Metadata{
		Name:        "claude-helper",
		Description: "Generate prompts and use it when help is needed.",
	})
	if err == nil {
		t.Fatal("expected validation error")
	}
}
