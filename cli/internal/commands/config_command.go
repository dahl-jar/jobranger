package commands

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	displaytext "github.com/dahl-jar/jobranger/cli/internal/display-text"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
	userfolders "github.com/dahl-jar/jobranger/cli/internal/user-folders"
)

func showConfig(locations userfolders.Folders, texts displaytext.Settings) (output string, failure logs.Failure, failedRead bool) {
	path := locations.ConfigFile()
	text, err := config.ReadText(path)
	if err == nil {
		_, err = config.Parse(text, filepath.Base(path), locations.Home)
	}
	if err != nil {
		output, failure = readFailure(err, texts)
		return output, failure, true
	}
	return "# " + printableText(path) + "\n" + strings.TrimRight(text, "\n") + "\n", "", false
}

func readFailure(err error, texts displaytext.Settings) (string, logs.Failure) {
	if errors.Is(err, config.ErrMissing) {
		return texts.Missing + "\n", logs.ConfigMissing
	}
	if invalid, ok := errors.AsType[*config.InvalidError](err); ok {
		var output strings.Builder
		for _, problem := range invalid.Problems {
			output.WriteString(texts.Problem(problem) + "\n")
		}
		return output.String(), logs.ConfigInvalid
	}
	return texts.Access + "\n", logs.ConfigInvalid
}
