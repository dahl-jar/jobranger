package duplicateads

import "strings"

var regions = words{
	countryBokmal: true, "noreg": true, countryEnglish: true, "agder": true, "akershus": true, "buskerud": true,
	"finnmark": true, "innlandet": true, "møre og romsdal": true, "nordland": true, "rogaland": true,
	"telemark": true, "troms": true, "trøndelag": true, "vestfold": true, "vestland": true, "østfold": true,
	"viken": true, "vestfold og telemark": true, "troms og finnmark": true,
}

var qualifiers = wordSet("greater region area metropolitan kommune municipality i")

func places(location string) words {
	cities := make(words)
	parts := strings.FieldsFunc(location, func(letter rune) bool { return strings.ContainsRune(",;/|\n", letter) })
	for _, part := range parts {
		name := normalized(part)
		if regions[name] {
			continue
		}
		for word := range strings.FieldsSeq(name) {
			if !qualifiers[word] {
				cities[word] = true
			}
		}
	}
	return cities
}

func (cities words) overlaps(other words) bool {
	if len(cities) == 0 || len(other) == 0 {
		return true
	}
	for city := range cities {
		if other[city] {
			return true
		}
	}
	return false
}
