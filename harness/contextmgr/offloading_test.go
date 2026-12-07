package contextmgr

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"hino/harness/artifact"
	"hino/schema"
)

func TestOffloadLargeResult(t *testing.T) {
	ctx := context.Background()
	store, err := artifact.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	content := "HEAD" + strings.Repeat("服务日志", 500) + "TAIL"
	original := schema.ToolResult{CallID: "c1", Name: "read_log", Content: content, IsError: true}
	got, err := OffloadToolResult(ctx, store, original, 512)
	if err != nil {
		t.Fatal(err)
	}
	if got.ArtifactID == "" || got.OriginalRunes != utf8.RuneCountInString(content) || utf8.RuneCountInString(got.Content) > 512 {
		t.Fatalf("bad reference: %+v", got)
	}
	if !strings.Contains(got.Content, got.ArtifactID) || !strings.Contains(got.Content, TruncationMarker) || !strings.Contains(got.Content, "HEAD") || !strings.HasSuffix(got.Content, "TAIL") {
		t.Fatal(got.Content)
	}
	if got.CallID != original.CallID || got.Name != original.Name || !got.IsError || original.Content != content {
		t.Fatal("metadata/evidence lost")
	}
	var all strings.Builder
	for offset := 0; ; {
		page, err := store.Read(ctx, got.ArtifactID, offset, 100)
		if err != nil {
			t.Fatal(err)
		}
		all.WriteString(page.Content)
		if page.EOF {
			break
		}
		offset = page.NextOffset
	}
	if all.String() != content {
		t.Fatal("original artifact differs")
	}
	again, err := OffloadToolResult(ctx, store, got, 512)
	if err != nil || again != got {
		t.Fatal("reference was re-offloaded")
	}
}

func TestOffloadSmallResult(t *testing.T) {
	store, err := artifact.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	original := schema.ToolResult{CallID: "c1", Name: "read_log", Content: "short"}
	got, err := OffloadToolResult(context.Background(), store, original, 512)
	if err != nil || got != original {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

type failingArtifactStore struct {
	artifact.Store
	saved int
	err   error
}

func (s *failingArtifactStore) Save(ctx context.Context, content string) (artifact.Ref, error) {
	s.saved++
	if s.saved == 2 {
		return artifact.Ref{}, s.err
	}
	return s.Store.Save(ctx, content)
}

func TestOffloadSaveFailed(t *testing.T) {
	store, err := artifact.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	expected := errors.New("disk full")
	failing := &failingArtifactStore{Store: store, err: expected}
	raw := strings.Repeat("A", 1000)
	original := []schema.ToolResult{{Name: "read_log", Content: raw}, {Name: "read_log", Content: raw}, {Name: "read_log", Content: raw}}
	got, err := OffloadToolResults(context.Background(), failing, original, 512)
	if !errors.Is(err, expected) || len(got) != 3 {
		t.Fatal(err)
	}
	if got[0].ArtifactID == "" || got[1] != original[1] || got[2] != original[2] || original[0].Content != raw || original[0].ArtifactID != "" {
		t.Fatal("failed batch lost raw evidence")
	}
}

func TestOffloadArtifactPageNotRecursive(t *testing.T) {
	store, err := artifact.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	page := schema.ToolResult{Name: artifact.ReadToolName, Content: `{"content":"abc","next_offset":3,"eof":true}`}
	got, err := OffloadToolResult(context.Background(), store, page, 512)
	if err != nil || got != page {
		t.Fatal("page changed", err)
	}
	page.Content = strings.Repeat("A", 1000)
	got, err = OffloadToolResult(context.Background(), store, page, 512)
	if !errors.Is(err, ErrInvalidOffloadConfig) || got != page {
		t.Fatal("oversized success must not be truncated or offloaded", err)
	}
}
