package builtin

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"
)

func mapSearchReader(tree fs.FS) searchReader {
	return func(ctx context.Context, path string, limit int64) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := fs.ReadFile(tree, path)
		if int64(len(data)) > limit {
			return nil, ErrFileTooLarge
		}
		return data, err
	}
}

func TestScanCodeLiteralAndLines(t *testing.T) {
	tree := fstest.MapFS{
		"a.go":     {Data: []byte("other\r\n中文 Foo.* Foo.*\r\nfoo.*\nFoo.*")},
		"src/b.go": {Data: []byte("Foo.*\n")},
		"empty":    {},
	}
	got, err := scanCode(context.Background(), tree, mapSearchReader(tree), "Foo.*", 0, defaultSearchLimits)
	if err != nil || !got.Complete || got.ScannedFiles != 3 || len(got.Matches) != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	want := []SearchMatch{{Path: "a.go", Line: 2, Preview: "中文 Foo.* Foo.*"}, {Path: "a.go", Line: 4, Preview: "Foo.*"}, {Path: "src/b.go", Line: 1, Preview: "Foo.*"}}
	for i := range want {
		if got.Matches[i] != want[i] {
			t.Fatalf("match %d: %+v", i, got.Matches[i])
		}
	}
	got, err = scanCode(context.Background(), tree, mapSearchReader(tree), "absent", 0, defaultSearchLimits)
	if err != nil || !got.Complete || got.Matches == nil || len(got.Matches) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestScanCodeSkips(t *testing.T) {
	tree := fstest.MapFS{
		".git/config": {Data: []byte("needle")}, ".env": {Data: []byte("needle")},
		"vendor/x.go": {Data: []byte("needle")}, "node_modules/x.js": {Data: []byte("needle")},
		"link":   {Mode: fs.ModeSymlink, Data: []byte("needle")},
		"binary": {Data: []byte("needle\x00")}, "invalid": {Data: []byte{255}},
		"too-large": {Data: []byte(strings.Repeat("x", 65))}, "ok": {Data: []byte("needle")},
	}
	limits := searchLimits{entries: 100, files: 100, fileBytes: 64, totalBytes: 1024}
	got, err := scanCode(context.Background(), tree, mapSearchReader(tree), "needle", 0, limits)
	if err != nil || got.Complete || got.SkippedDirectories != 3 || got.SkippedFiles != 5 || got.ScannedFiles != 1 || len(got.Matches) != 1 || got.Matches[0].Path != "ok" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestScanCodeLimits(t *testing.T) {
	tree := fstest.MapFS{"a": {Data: []byte("needle\nneedle\n")}, "b": {Data: []byte("needle\n")}}
	for _, tc := range []struct {
		name   string
		limits searchLimits
		max    int
		count  int
	}{
		{"match_limit", searchLimits{100, 100, 32, 1024}, 1, 1},
		{"entry_limit", searchLimits{1, 100, 32, 1024}, 10, 2},
		{"file_limit", searchLimits{100, 1, 32, 1024}, 10, 2},
		{"byte_limit", searchLimits{100, 100, 32, 40}, 10, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := scanCode(context.Background(), tree, mapSearchReader(tree), "needle", tc.max, tc.limits)
			if err != nil || got.Complete || got.StopReason != tc.name || len(got.Matches) != tc.count {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
	// The failed read consumes its reserved allowance including the overflow byte.
	got, err := scanCode(context.Background(), tree, func(context.Context, string, int64) ([]byte, error) { return nil, fs.ErrPermission }, "needle", 10, searchLimits{100, 100, 32, 65})
	if err != nil || got.StopReason != "byte_limit" || got.SkippedFiles != 1 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestScanCodeOutputLimit(t *testing.T) {
	line := "needle" + strings.Repeat("<", 506)
	tree := fstest.MapFS{"a": {Data: []byte(strings.Repeat(line+"\n", 100))}}
	got, err := scanCode(context.Background(), tree, mapSearchReader(tree), "needle", 100, defaultSearchLimits)
	if err != nil || got.Complete || got.StopReason != "output_limit" || len(got.Matches) == 0 || len(got.Matches) >= 100 {
		t.Fatalf("matches=%d, reason=%q err=%v", len(got.Matches), got.StopReason, err)
	}
	encoded, err := json.Marshal(got)
	if err != nil || len(encoded) > 64*1024 {
		t.Fatalf("bytes=%d err=%v", len(encoded), err)
	}
}

func TestScanCodePreviewUTF8(t *testing.T) {
	line := strings.Repeat("中", 400) + "needle" + strings.Repeat("文", 400)
	preview, truncated := searchPreview([]byte(line), strings.Index(line, "needle"))
	if !truncated || !utf8.ValidString(preview) || len(preview) > maxSearchPreview || !strings.Contains(preview, "needle") {
		t.Fatalf("invalid preview: %q", preview)
	}
}

func TestScanCodeInvalidAndCanceled(t *testing.T) {
	for _, tc := range []struct {
		query string
		max   int
	}{{"", 0}, {"  ", 0}, {"a\nb", 0}, {"a\x00b", 0}, {strings.Repeat("中", 257), 0}, {"x", 101}, {"x", -1}} {
		if _, err := validateSearch(tc.query, tc.max); !errors.Is(err, ErrInvalidSearch) {
			t.Fatalf("%q %d: %v", tc.query, tc.max, err)
		}
	}
	tree := fstest.MapFS{"a": {Data: []byte("needle")}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := scanCode(ctx, tree, mapSearchReader(tree), "needle", 0, defaultSearchLimits); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
