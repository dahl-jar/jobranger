package lenientvalues

import "strings"

func Flag(text string) (value bool, ok bool) {
	switch strings.ToLower(text) {
	case "1", "t", "y", "on", "yes", "true":
		return true, true
	case "0", "f", "n", "no", "off", "false":
		return false, true
	default:
		return false, false
	}
}

func FlagOf(number float64) (value bool, ok bool) {
	if number == 1 {
		return true, true
	}
	return false, number == 0
}
