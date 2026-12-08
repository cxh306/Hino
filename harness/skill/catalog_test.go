package skill

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func putSkill(t *testing.T, root, name, data string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
func valid(name, body string) string {
	return "---\nname: " + name + "\ndescription: Diagnose service issues\n---\n" + body + "\n"
}

func TestCatalogDiscoveryAndSnapshot(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	putSkill(t, root, "z-skill", valid("z-skill", "private body z"))
	putSkill(t, root, "a-skill", valid("a-skill", "中文正文 A"))
	c, err := Discover(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	m := c.Metadata()
	if len(m) != 2 || m[0].Name != "a-skill" || m[1].Name != "z-skill" || strings.Contains(m[0].Description, "中文正文") {
		t.Fatalf("bad catalog: %+v", m)
	}
	m[0].Name = "mutated"
	if c.Metadata()[0].Name != "a-skill" {
		t.Fatal("metadata aliases internal slice")
	}
	putSkill(t, root, "a-skill", valid("a-skill", "changed"))
	d, err := c.Load(ctx, "a-skill")
	if err != nil || d.Instructions != "中文正文 A" {
		t.Fatal(d, err)
	}
	for _, name := range []string{"missing", "../a-skill", "a-skill/SKILL.md"} {
		if _, err := c.Load(ctx, name); !errors.Is(err, ErrUnknownSkill) {
			t.Fatalf("%q: %v", name, err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.Load(canceled, "a-skill"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := Discover(canceled, root); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := c.Load(ctx, "a-skill")
			if err != nil || d.Instructions != "中文正文 A" {
				t.Error(d, err)
			}
			_ = c.Metadata()
		}()
	}
	wg.Wait()
}

func TestCatalogRejectsInvalid(t *testing.T) {
	for _, tc := range []struct{ name, data string }{
		{"bad-name", valid("different", "body")},
		{"bad-name", "name: bad-name\ndescription: a\nbody"},
		{"bad-name", "---\nname: bad-name\nname: bad-name\ndescription: a\n---\nbody"},
		{"bad-name", "---\nname: bad-name\ndescription: |\n  text\n---\nbody"},
		{"bad-name", "---\nname: bad-name\ndescription: a\nallowed-tools: x\n---\nbody"},
		{"bad-name", valid("bad-name", " ")},
		{"bad-name", valid("bad-name", strings.Repeat("中", MaxInstructionsRunes+1))},
		{"bad-name", valid("bad-name", strings.Repeat("x", MaxFileBytes))},
		{"bad-name", valid("bad-name", "\xff")},
		{"Bad_Name", valid("Bad_Name", "body")},
	} {
		t.Run(tc.name+fmt.Sprint(len(tc.data)), func(t *testing.T) {
			root := t.TempDir()
			putSkill(t, root, tc.name, tc.data)
			if _, err := Discover(context.Background(), root); !errors.Is(err, ErrInvalidSkill) {
				t.Fatalf("wanted invalid skill, got %v", err)
			}
		})
	}
	root := t.TempDir()
	for i := 0; i <= MaxSkills; i++ {
		name := fmt.Sprintf("skill-%02d", i)
		putSkill(t, root, name, valid(name, "body"))
	}
	if _, err := Discover(context.Background(), root); !errors.Is(err, ErrInvalidSkill) {
		t.Fatal(err)
	}
}

func TestCatalogRejectsSymlink(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	outside := t.TempDir()
	putSkill(t, outside, "valid", valid("valid", "outside"))
	if err := os.Symlink(filepath.Join(outside, "valid"), filepath.Join(root, "valid")); err != nil {
		t.Skip(err)
	}
	if _, err := Discover(ctx, root); !errors.Is(err, ErrInvalidSkill) {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "valid")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "valid"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "valid", "SKILL.md"), filepath.Join(root, "valid", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := Discover(ctx, root); !errors.Is(err, ErrInvalidSkill) {
		t.Fatal(err)
	}
}

func TestCatalogQuotedMetadata(t *testing.T) {
	e, err := parse([]byte("---\r\nname: quoted\r\ndescription: \"A: B # C\"\r\n---\r\nbody\r\n"))
	if err != nil || e.metadata.Description != "A: B # C" || e.document.Instructions != "body" {
		t.Fatal(e, err)
	}
}
