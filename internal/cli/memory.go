package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"hino/harness/memory"
)

// 显式记忆管理不需要模型，也不会消耗 Agent Run 的模型预算。
func runMemory(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("memory requires put, search or delete")
	}
	command := args[0]
	switch command {
	case "put", "search", "delete":
	default:
		return fmt.Errorf("unknown memory command: %s", command)
	}
	fs := flag.NewFlagSet("memory "+command, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "memory directory (required)")
	var key string
	if command != "search" {
		fs.StringVar(&key, "key", "", "memory keyword")
	}
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	content := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if (command == "put" && (strings.TrimSpace(key) == "" || content == "")) ||
		(command == "delete" && (strings.TrimSpace(key) == "" || content != "")) ||
		(command == "search" && content == "") {
		return errors.New("invalid memory command arguments")
	}
	store, err := memory.NewLocalStore(*dir)
	if err != nil {
		return err
	}
	switch command {
	case "put":
		return store.Put(ctx, memory.Note{Key: key, Content: content})
	case "delete":
		return store.Delete(ctx, key)
	default:
		notes, err := store.Search(ctx, content)
		if err != nil {
			return err
		}
		if notes == nil {
			notes = []memory.Note{}
		}
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(notes)
	}
}
