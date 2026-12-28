package commands

import (
	"fmt"
	"path/filepath"
	"strings"

	displaytext "github.com/dahl-jar/jobranger/cli/internal/display-text"
)

const (
	versionOption = "--version"
	helpOption    = "--help"
)

type request struct {
	selected                              command
	unknown                               []string
	hasID, help, version, misuse, missing bool
}

func readCommandLine(arguments []string) *request {
	if len(arguments) > 0 && filepath.IsAbs(arguments[0]) && filepath.Base(arguments[0]) == program {
		arguments = arguments[1:]
	}
	parsed := &request{selected: tree()}
	var winner string
	for i, word := range arguments {
		if word == "--" {
			for _, literal := range arguments[i+1:] {
				parsed.argument(literal)
			}
			break
		}
		name, suffix, recognized := option(word, parsed.selected.path == "")
		if recognized {
			winner = parsed.chooseOption(name, winner)
			if suffix != "" {
				parsed.argument(suffix)
			}
			continue
		}
		if child, ok := parsed.selected.child(word); ok {
			parsed.selected = child
			continue
		}
		parsed.argument(word)
	}
	parsed.finish(winner)
	return parsed
}

func (parsed *request) chooseOption(name, winner string) string {
	if name == helpOption && !parsed.help {
		parsed.help = true
		winner = name
	}
	if name == versionOption && !parsed.version {
		parsed.version = true
		winner = name
	}
	return winner
}

func (parsed *request) finish(winner string) {
	missingID := parsed.selected.needsID && !parsed.hasID
	switch winner {
	case helpOption:
		parsed.unknown = nil
		parsed.version = false
	case versionOption:
		parsed.misuse = parsed.help || parsed.selected.path != ""
		parsed.help = false
		parsed.missing = missingID
	default:
		parsed.missing = parsed.selected.path != "" && len(parsed.selected.children) > 0 || missingID
	}
}

func option(word string, atRoot bool) (name, suffix string, recognized bool) {
	name = word
	if separator := strings.IndexAny(word, "=:"); separator >= 0 {
		name, suffix = word[:separator], word[separator+1:]
	}
	if name == helpOption || atRoot && name == versionOption {
		return name, suffix, true
	}
	if !strings.HasPrefix(word, "-h") && !strings.HasPrefix(word, "-?") {
		return "", "", false
	}
	remainder := strings.TrimLeft(word[1:], "h?")
	if remainder == "" {
		return helpOption, "", true
	}
	if remainder[0] == '=' || remainder[0] == ':' {
		remainder = remainder[1:]
	}
	return helpOption, remainder, true
}

func (parsed *request) argument(word string) {
	if parsed.selected.needsID && !parsed.hasID {
		parsed.hasID = true
		return
	}
	parsed.unknown = append(parsed.unknown, word)
}

func printableText(value string) string {
	return string([]rune(value))
}

func (parsed *request) errors(texts displaytext.Arguments) string {
	var lines []string
	for _, word := range parsed.unknown {
		lines = append(lines, fmt.Sprintf(texts.Unknown, printableText(word)))
	}
	if parsed.misuse {
		lines = append(lines, fmt.Sprintf(texts.Option, versionOption))
	}
	if parsed.missing {
		lines = append(lines, texts.Invalid)
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(append(lines, texts.Hint), "\n") + "\n"
}
