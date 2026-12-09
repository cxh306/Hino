package builtin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"unicode/utf8"
)

const (
	defaultSearchResults = 20
	maxSearchResults     = 100
	maxSearchPreview     = 512       // UTF-8 bytes, not runes
	maxSearchResultBytes = 60 * 1024 // encoded match array budget (metadata extra)
)

const ErrInvalidSearch builtinError = "invalid search query or result limit"

type SearchMatch struct {
	Path             string `json:"path"`
	Line             int    `json:"line"`
	Preview          string `json:"preview"`
	PreviewTruncated bool   `json:"preview_truncated"`
}

type SearchCodeOutput struct {
	Matches            []SearchMatch `json:"matches"`
	ScannedFiles       int           `json:"scanned_files"`
	SkippedFiles       int           `json:"skipped_files"`
	SkippedDirectories int           `json:"skipped_directories"`
	Complete           bool          `json:"complete"`
	StopReason         string        `json:"stop_reason,omitempty"`
}

// These are internal safety limits, not model-controlled settings.
type searchLimits struct {
	entries, files        int
	fileBytes, totalBytes int64
}

var defaultSearchLimits = searchLimits{entries: 10000, files: 2000, fileBytes: 512 * 1024, totalBytes: 32 * 1024 * 1024}

type searchReader func(context.Context, string, int64) ([]byte, error)

func validateSearch(query string, maxResults int) (int, error) {
	if strings.TrimSpace(query) == "" || strings.ContainsAny(query, "\r\n\x00") || !utf8.ValidString(query) || utf8.RuneCountInString(query) > 256 || maxResults < 0 || maxResults > maxSearchResults {
		return 0, ErrInvalidSearch
	}
	if maxResults == 0 {
		maxResults = defaultSearchResults
	}
	return maxResults, nil
}

// scanCode is intentionally independent of tool registration and os.Root.
// read must enforce root confinement and the supplied per-file byte limit.
func scanCode(ctx context.Context, tree fs.FS, read searchReader, query string, maxResults int, limits searchLimits) (SearchCodeOutput, error) {
	maxResults, err := validateSearch(query, maxResults)
	if err != nil {
		return SearchCodeOutput{}, err
	}
	out := SearchCodeOutput{Matches: make([]SearchMatch, 0)}
	var entries, attempted, encodedBytes int
	var consumed int64
	stop := errors.New("search limit reached")
	finish := func(reason string) error {
		out.StopReason = reason
		return stop
	}
	needle := []byte(query)
	err = fs.WalkDir(tree, ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if path == "." {
				return walkErr
			}
			if entry != nil && entry.IsDir() {
				out.SkippedDirectories++
			} else {
				out.SkippedFiles++
			}
			return nil
		}
		if path == "." {
			return nil
		}
		if entries >= limits.entries {
			return finish("entry_limit")
		}
		entries++
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") || entry.Name() == "node_modules" || entry.Name() == "vendor" {
				out.SkippedDirectories++
				return fs.SkipDir
			}
			return nil
		}
		// Do not intentionally follow links or inspect hidden/special files.
		if strings.HasPrefix(entry.Name(), ".") || !entry.Type().IsRegular() || !utf8.ValidString(path) {
			out.SkippedFiles++
			return nil
		}
		if attempted >= limits.files {
			return finish("file_limit")
		}
		if limits.totalBytes-consumed < limits.fileBytes+1 {
			return finish("byte_limit")
		}
		attempted++
		data, readErr := read(ctx, path, limits.fileBytes)
		if err := ctx.Err(); err != nil {
			return err
		}
		if readErr != nil {
			// The read may have consumed bytes before failing. Charge its
			// entire allowance so failed reads cannot bypass the scan budget.
			consumed += limits.fileBytes + 1
			out.SkippedFiles++
			return nil
		}
		consumed += int64(len(data))
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			out.SkippedFiles++
			return nil
		}
		out.ScannedFiles++
		for lineNo := 1; len(data) > 0; lineNo++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			line, rest, _ := bytes.Cut(data, []byte("\n"))
			data = rest
			line = bytes.TrimSuffix(line, []byte("\r"))
			if index := bytes.Index(line, needle); index >= 0 {
				preview, truncated := searchPreview(line, index)
				match := SearchMatch{Path: path, Line: lineNo, Preview: preview, PreviewTruncated: truncated}
				encoded, err := json.Marshal(match)
				if err != nil {
					return err
				}
				if encodedBytes+len(encoded)+1 > maxSearchResultBytes {
					return finish("output_limit")
				}
				encodedBytes += len(encoded) + 1
				out.Matches = append(out.Matches, match)
				if len(out.Matches) == maxResults {
					return finish("match_limit")
				}
			}
		}
		return nil
	})
	if ctx.Err() != nil {
		return SearchCodeOutput{}, ctx.Err()
	}
	if err != nil && !errors.Is(err, stop) {
		return SearchCodeOutput{}, err
	}
	out.Complete = err == nil && out.SkippedFiles == 0 && out.SkippedDirectories == 0
	return out, nil
}

// Keep the match near the beginning of the preview even for very long lines.
// Move slice boundaries to UTF-8 rune boundaries.
func searchPreview(line []byte, index int) (string, bool) {
	if len(line) <= maxSearchPreview {
		return string(line), false
	}
	start := max(0, index-maxSearchPreview/4)
	for start < index && !utf8.RuneStart(line[start]) {
		start++
	}
	end := min(len(line), start+maxSearchPreview)
	for end < len(line) && !utf8.RuneStart(line[end]) {
		end--
	}
	return string(line[start:end]), true
}
