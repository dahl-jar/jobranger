package profile

import (
	"strconv"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

const factsLimit = 1200

const aboutLimit = 4000

const documentLimit = 10

const nameLimit = 120

const documentTextLimit = 12000

const notesLimit = 40000

const guidanceLimit = 12000

func fieldLength(section *config.Section, key, value string, limit int) int {
	length := unicodetext.Length(value)
	if length > limit {
		section.Fail(key, config.TooLong, strconv.Itoa(limit))
	}
	return length
}
