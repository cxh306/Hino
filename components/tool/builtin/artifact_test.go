package builtin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"hino/components/structured"
	"hino/harness/artifact"
)

func TestReadArtifactToolJSONBudget(t *testing.T) {
	ctx := context.Background()
	store, err := artifact.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// NUL、HTML 特殊字符等在 JSON 中需要转义。
	content := strings.Repeat("\x00<\"\\\n中文🚀", 100)
	ref, err := store.Save(ctx, content)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := NewReadArtifactTool(structured.NewSchemaRegistry(), store, 512)
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for offset := 0; ; {
		output, err := reader.Execute(ctx, fmt.Sprintf(`{"artifact_id":%q,"offset":%d,"limit":1000}`, ref.ID, offset))
		if err != nil {
			t.Fatal(err)
		}
		if utf8.RuneCountInString(output) > 512 {
			t.Fatal("encoded page exceeds configured limit")
		}
		var page artifact.Page
		if err := json.Unmarshal([]byte(output), &page); err != nil {
			t.Fatal(err)
		}
		all.WriteString(page.Content)
		if page.EOF {
			break
		}
		if page.NextOffset <= offset {
			t.Fatal("no progress")
		}
		offset = page.NextOffset
	}
	if all.String() != content {
		t.Fatal("retrieved content differs")
	}
	for _, args := range []string{`{"artifact_id":"../secret","offset":0,"limit":1}`, `{"artifact_id":"artifact-no","offset":0,"limit":1}`, fmt.Sprintf(`{"artifact_id":%q,"offset":-1,"limit":1}`, ref.ID), fmt.Sprintf(`{"artifact_id":%q,"offset":0,"limit":1001}`, ref.ID)} {
		if _, err := reader.Execute(ctx, args); err == nil {
			t.Fatalf("accepted invalid request %s", args)
		}
	}
}
