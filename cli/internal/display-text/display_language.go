package displaytext

import "strings"

type Language string

const (
	english   Language = "en"
	norwegian Language = "nb"
)

const (
	allLocales    = "LC_ALL"
	defaultLocale = "LANG"
)

func Choose(configured string, lookup func(name string) (string, bool)) Language {
	if configured == string(english) || configured == string(norwegian) {
		return Language(configured)
	}

	locale, _ := lookup(allLocales)
	if locale == "" {
		locale, _ = lookup(defaultLocale)
	}
	if end := strings.IndexAny(locale, "_-.@"); end >= 0 {
		locale = locale[:end]
	}
	switch strings.ToLower(locale) {
	case "nb", "no", "nn":
		return norwegian
	default:
		return english
	}
}
