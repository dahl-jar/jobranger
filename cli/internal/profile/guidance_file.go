package profile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

func LoadGuidance(path string) (string, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, statErr := os.Lstat(path); errors.Is(statErr, fs.ErrNotExist) {
			return "", nil
		}
	}
	if err != nil {
		return "", guidanceError(path, config.Unreadable, "")
	}
	if !utf8.Valid(content) {
		return "", guidanceError(path, config.NotUTF8, "")
	}
	text := strings.ReplaceAll(string(content), "\ufeff", "")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = unicodetext.TrimSpace(text)
	if unicodetext.Length(text) > guidanceLimit {
		return "", guidanceError(path, config.TooLong, strconv.Itoa(guidanceLimit))
	}
	return text, nil
}

func guidanceError(path string, kind config.Kind, limit string) error {
	return &config.InvalidError{Problems: []config.Problem{{Location: filepath.Base(path), Kind: kind, Limit: limit}}}
}
