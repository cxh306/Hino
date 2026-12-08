package builtin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"hino/components/structured"
	"hino/harness/skill"
)

func TestLoadSkillToolProgressiveDisclosure(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dir := filepath.Join(root, "diagnosis")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	body := "PRIVATE PROCEDURE: <诊断> \"test\""
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: diagnosis\ndescription: Diagnose problems\n---\n"+body+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	catalog, err := skill.Discover(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	sr := structured.NewSchemaRegistry()
	loader, err := NewLoadSkillTool(ctx, sr, catalog, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := loader.Info()
	if info.Name != LoadSkillName || !info.ParallelSafe || !strings.Contains(info.Description, "Diagnose problems") || strings.Contains(info.Description, "PRIVATE PROCEDURE") {
		t.Fatalf("unexpected info %+v", info)
	}
	raw, err := loader.Execute(ctx, `{"name":"diagnosis"}`)
	if err != nil {
		t.Fatal(err)
	}
	var doc skill.Document
	if err := json.Unmarshal([]byte(raw), &doc); err != nil || doc.Instructions != body {
		t.Fatal(doc, err)
	}
	n := utf8.RuneCountInString(raw)
	if _, err := NewLoadSkillTool(ctx, sr, catalog, n-1); err == nil {
		t.Fatal("accepted truncating result limit")
	}
	bounded, err := NewLoadSkillTool(ctx, sr, catalog, n)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := bounded.Execute(ctx, `{"name":"diagnosis"}`); err != nil || out != raw {
		t.Fatal(out, err)
	}
	for _, args := range []string{`{}`, `{"name":"../diagnosis"}`, `{"name":"missing"}`} {
		if _, err := loader.Execute(ctx, args); err == nil {
			t.Fatalf("accepted %s", args)
		}
	}
}
