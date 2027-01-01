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
		return "", guidanceError(path, config.Problem{Kind: config.Unreadable})
	}
	if !utf8.Valid(content) {
		return "", guidanceError(path, config.Problem{Kind: config.NotUTF8})
	}
	text := strings.ReplaceAll(string(content), "\ufeff", "")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if line := unicodetext.PictureLine(text); line != 0 {
		return "", guidanceError(path, config.Problem{Kind: config.PictureSign, Line: line})
	}
	text = unicodetext.TrimSpace(text)
	if unicodetext.Length(text) > guidanceLimit {
		return "", guidanceError(path, config.Problem{Kind: config.TooLong, Limit: strconv.Itoa(guidanceLimit)})
	}
	return text, nil
}

func guidanceError(path string, problem config.Problem) error {
	problem.Location = filepath.Base(path)
	return &config.InvalidError{Problems: []config.Problem{problem}}
}
