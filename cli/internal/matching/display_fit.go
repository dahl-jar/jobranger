package matching

import (
	"strings"
	"unicode/utf8"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

type Fit string

const (
	Strong    Fit = strongStatus
	Partial   Fit = "partial"
	OnRequest Fit = "on_request"
)

func (ad RatedAd) Fit(targets config.Targets) Fit {
	if ad.Match == nil {
		return Partial
	}
	if !reportable(ad.Match.Status) {
		return OnRequest
	}
	if ad.Match.Status == strongStatus && placeMatches(ad.Location, targets.Places) {
		return Strong
	}
	return Partial
}

func placeMatches(location string, places []string) bool {
	if len(places) == 0 {
		return true
	}
	location = unicodetext.CollapseSpace(unicodetext.Fold(location))
	if location == "" {
		return true
	}
	for _, place := range places {
		if containsPlace(location, unicodetext.CollapseSpace(unicodetext.Fold(place))) {
			return true
		}
	}
	return false
}

func containsPlace(location, place string) bool {
	for offset := range location {
		if strings.HasPrefix(location[offset:], place) && wordBoundary(location, offset) && wordBoundary(location, offset+len(place)) {
			return true
		}
	}
	return false
}

func wordBoundary(text string, offset int) bool {
	before, _ := utf8.DecodeLastRuneInString(text[:offset])
	after, _ := utf8.DecodeRuneInString(text[offset:])
	return unicodetext.IsWord(before) != unicodetext.IsWord(after)
}
