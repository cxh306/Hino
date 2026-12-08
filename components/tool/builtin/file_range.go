package builtin

import "bytes"

const (
	maxReadFileLines  = 200
	maxReadFileOutput = 64 * 1024
)

const (
	ErrInvalidWorkspace       builtinError = "workspace is required"
	ErrInvalidLineRange       builtinError = "invalid line range; use 1-based inclusive lines, at most 200 per call"
	ErrLineOutOfRange         builtinError = "start_line is beyond the end of the file"
	ErrReadFileOutputTooLarge builtinError = "file excerpt exceeds 64 KiB; request fewer lines"
)

// ReadFileOutput preserves source bytes, including CRLF and trailing newlines.
// For an empty file, StartLine and EndLine are both zero.
type ReadFileOutput struct {
	Path       string `json:"path"`
	StartLine  int    `json:"start_line"`
	EndLine    int    `json:"end_line"`
	TotalLines int    `json:"total_lines"`
	HasMore    bool   `json:"has_more"`
	Content    string `json:"content"`
}

func validateLineRange(start, end int) error {
	if start == 0 {
		start = 1
	}
	if start < 1 || end < 0 || (end != 0 && (end < start || end-start >= maxReadFileLines)) {
		return ErrInvalidLineRange
	}
	return nil
}

func selectFileLines(data []byte, start, end int) (ReadFileOutput, error) {
	if err := validateLineRange(start, end); err != nil {
		return ReadFileOutput{}, err
	}
	if start == 0 {
		start = 1
	}
	if len(data) == 0 && start == 1 {
		return ReadFileOutput{}, nil
	}
	var out ReadFileOutput
	var from, to int
	// Walk the file once, without allocating a slice per line. A final LF
	// terminates the last line; it does not create a phantom empty line.
	for pos := 0; pos < len(data); {
		n := bytes.IndexByte(data[pos:], '\n')
		next := len(data)
		if n >= 0 {
			next = pos + n + 1
		}
		out.TotalLines++
		line := out.TotalLines
		if line >= start && line-start < maxReadFileLines && (end == 0 || line <= end) {
			if out.StartLine == 0 {
				from = pos
				out.StartLine = line
			}
			to = next
			out.EndLine = line
		}
		pos = next
	}
	if out.StartLine == 0 {
		return ReadFileOutput{}, ErrLineOutOfRange
	}
	if to-from > maxReadFileOutput {
		return ReadFileOutput{}, ErrReadFileOutputTooLarge
	}
	out.Content = string(data[from:to])
	out.HasMore = out.EndLine < out.TotalLines
	return out, nil
}
