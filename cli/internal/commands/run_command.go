package commands

import (
	"context"
	"errors"
	"io"
	"log"
	"syscall"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	displaytext "github.com/dahl-jar/jobranger/cli/internal/display-text"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
	userfolders "github.com/dahl-jar/jobranger/cli/internal/user-folders"
)

type Environment struct {
	Lookup         func(string) (string, bool)
	Stdout, Stderr io.Writer
	Now            func() time.Time
	Version        string
}

const (
	success    = 0
	failed     = 1
	usageError = 2
)

func Run(ctx context.Context, arguments []string, environment Environment) int {
	log.SetOutput(io.Discard)
	if ctx.Err() != nil {
		return failed
	}
	locations, err := userfolders.Resolve(environment.Lookup)
	language := chooseLanguage(locations, err, environment.Lookup)
	var writer *logs.Writer
	if err == nil {
		writer = logs.New(locations.LogDir(), environment.Now)
		writer.RemoveOldDays()
	}
	parsed := readCommandLine(arguments)
	texts := displaytext.ArgumentsFor(language)
	if diagnostics := parsed.errors(texts); diagnostics != "" {
		return reportFailure(environment.Stderr, diagnostics, usageError)
	}
	switch {
	case parsed.version:
		return printOutput(environment.Stdout, program+" "+environment.Version+"\n")
	case parsed.help || parsed.selected.path == "":
		return printOutput(environment.Stdout, help(parsed.selected, displaytext.HelpFor(language)))
	case parsed.selected.path == showPath:
		return printConfig(environment.Stdout, locations, displaytext.SettingsFor(language), writer)
	default:
		return reportFailure(environment.Stderr, texts.Unavailable+"\n", failed)
	}
}

func chooseLanguage(locations userfolders.Folders, resolveErr error, lookup func(string) (string, bool)) displaytext.Language {
	var configured string
	if resolveErr == nil {
		configured, _ = config.Language(locations.ConfigFile())
	}
	return displaytext.Choose(configured, lookup)
}

func reportFailure(stderr io.Writer, message string, status int) int {
	_ = write(stderr, message)
	return status
}

func printConfig(stdout io.Writer, locations userfolders.Folders, settings displaytext.Settings, writer *logs.Writer) int {
	if writer == nil {
		return showResult(stdout, settings.Access+"\n", logs.ConfigInvalid, true, nil)
	}
	output, failure, failedRead := showConfig(locations, settings)
	return showResult(stdout, output, failure, failedRead, writer)
}

func printOutput(stdout io.Writer, output string) int {
	if err := write(stdout, output); err != nil && !errors.Is(err, syscall.EPIPE) {
		return failed
	}
	return success
}

func write(writer io.Writer, text string) error {
	count, err := io.WriteString(writer, text)
	if err != nil {
		return err
	}
	if count != len(text) {
		return io.ErrShortWrite
	}
	return nil
}

func showResult(stdout io.Writer, output string, failure logs.Failure, failedRead bool, writer *logs.Writer) int {
	err := write(stdout, output)
	if errors.Is(err, syscall.EPIPE) {
		return success
	}
	if writer != nil {
		if failedRead {
			writer.SettingsReadFailed(failure)
		}
		if err != nil {
			writer.SettingsReadFailed(logs.OutputFailed)
		}
	}
	if failedRead || err != nil {
		return failed
	}
	return success
}
