package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
)

func ReadText(path string) (string, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return "", ErrMissing
	}
	if err != nil {
		return "", fileError(path, Unreadable)
	}
	if !utf8.Valid(content) {
		return "", fileError(path, NotUTF8)
	}
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.TrimPrefix(text, "\ufeff"), nil
}

func fileError(path string, kind Kind) error {
	return &InvalidError{Problems: []Problem{{Location: filepath.Base(path), Kind: kind}}}
}
