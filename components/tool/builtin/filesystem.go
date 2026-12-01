package builtin

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"unicode/utf8"
)

// builtinError 只包含可以安全反馈给模型的固定错误信息。
type builtinError string

func (e builtinError) Error() string {
	return string(e)
}

func (e builtinError) ToolFeedback() string {
	return string(e)
}

const (
	ErrInvalidPath builtinError = "invalid relative file path"

	ErrFileTooLarge builtinError = "file exceeds the allowed size"

	ErrNotRegularFile builtinError = "not a regular file"

	ErrInvalidText builtinError = "file is not valid UTF-8 text"

	ErrLogOutputTooLarge builtinError = "log output too large; request fewer lines"
)

const (
	maxConfigBytes = 64 * 1024
	maxLogBytes    = 4 * 1024 * 1024
	maxLogOutput   = 64 * 1024
)

// validateRoot 在工具初始化阶段检查允许访问的目录。
func validateRoot(root string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("root directory is required")
	}

	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}

	dir, err := os.OpenRoot(abs)
	if err != nil {
		return "", fmt.Errorf("open root directory: %w", err)
	}
	defer dir.Close()

	return abs, nil
}

// readBoundedFile 读取指定根目录中的有界文本文件。
func readBoundedFile(
	ctx context.Context,
	root string,
	path string,
	maxBytes int64,
) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if !filepath.IsLocal(path) {
		return nil, ErrInvalidPath
	}

	if maxBytes <= 0 {
		return nil, fmt.Errorf("maxBytes must be positive")
	}

	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open root: %w", err)
	}
	defer dir.Close()

	// 提前拒绝目录、FIFO 和其他特殊文件。
	info, err := dir.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat file: %w", err)
	}

	if !info.Mode().IsRegular() {
		return nil, ErrNotRegularFile
	}

	if info.Size() > maxBytes {
		return nil, ErrFileTooLarge
	}

	// O_NONBLOCK 避免意外打开 FIFO 时无限等待。
	// 当前实现面向 macOS/Linux。
	file, err := dir.OpenFile(
		path,
		os.O_RDONLY|syscall.O_NONBLOCK,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	defer file.Close()

	// 再次检查实际打开的文件，防止检查与打开之间发生变化。
	info, err = file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat opened file: %w", err)
	}

	if !info.Mode().IsRegular() {
		return nil, ErrNotRegularFile
	}

	if info.Size() > maxBytes {
		return nil, ErrFileTooLarge
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	data, err := io.ReadAll(
		io.LimitReader(file, maxBytes+1),
	)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	// 防止文件在读取过程中继续增长。
	if int64(len(data)) > maxBytes {
		return nil, ErrFileTooLarge
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if !utf8.Valid(data) {
		return nil, ErrInvalidText
	}

	return data, nil
}
