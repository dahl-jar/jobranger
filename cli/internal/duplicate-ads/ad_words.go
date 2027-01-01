package duplicateads

import (
	"maps"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	jobtitles "github.com/dahl-jar/jobranger/cli/internal/job-titles"
	pagetext "github.com/dahl-jar/jobranger/cli/internal/page-text"
	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

const (
	companyLength  = 3
	countryEnglish = "norway"
	countryBokmal  = "norge"
)

type words map[string]bool

func normalized(text string) string {
	return strings.Join(strings.FieldsFunc(unicodetext.Fold(text), func(letter rune) bool {
		return !unicodetext.IsWord(letter) && letter != '+' && letter != '#'
	}), " ")
}

func SameTitle(left, right string) bool {
	return normalized(left) == normalized(right)
}

func companies(text string) words {
	names := make(words)
	for word := range strings.FieldsSeq(normalized(text)) {
		switch word {
		case "avd", "via":
			return names
		case "as", "asa", "sf", "ans", "hf", countryBokmal, countryEnglish, "group", "services":
			continue
		default:
			names[word] = true
		}
	}
	return names
}

func (names words) matches(other words) bool {
	if len(names) == len(other) {
		return len(names) > 0 && maps.Equal(names, other)
	}
	if len(names) > len(other) {
		names, other = other, names
	}
	hasLongWord := false
	for word := range names {
		if !other[word] {
			return false
		}
		hasLongWord = hasLongWord || unicodetext.Length(word) >= companyLength
	}
	return hasLongWord
}

func SameCompany(left, right string) bool {
	return companies(left).matches(companies(right))
}

const (
	longText    = 120
	phraseWords = 5
)

func wordSet(text string) words {
	result := make(words)
	for word := range strings.FieldsSeq(text) {
		result[word] = true
	}
	return result
}

var roleNames = wordSet("android ios web mobile windows macos linux embedded frontend backend fullstack " +
	"java kotlin scala net c# f# c++ c python go golang rust ruby rails " +
	"php javascript typescript node react angular vue svelte swift flutter dart " +
	"elixir erlang haskell clojure data devops cloud security test qa ml ai")

var roleNouns = strings.Fields("utvikler utviklere developer developers ingeniør engineer arkitekt architect " +
	"konsulent consultant programmerer programmer spesialist specialist rådgiver ekspert expert leder lead tester")

func roles(tokens []string) words {
	found := make(words)
	for _, word := range tokens {
		if roleNames[word] {
			found[word] = true
			continue
		}
		for _, noun := range roleNouns {
			if stem, ok := strings.CutSuffix(word, noun); ok && roleNames[stem] {
				found[stem] = true
				break
			}
		}
	}
	return found
}

type profile struct {
	ad                                     ads.Ad
	key, address, title, level             string
	company, cities, titleRoles, textRoles words
	text                                   []rune
	counts                                 map[rune]int
	phrases                                map[[phraseWords]string]bool
	hasDescription, hasWording             bool
}

func describe(ad ads.Ad) *profile {
	title := normalized(ad.Title)
	level, _ := jobtitles.Level(ad.Title)
	return &profile{
		ad: ad, key: ads.DuplicateKey(ad.Company, ad.Title),
		address: pagetext.ComparableURL(ad.URL), title: title, level: level,
		company: companies(ad.Company), cities: places(ad.Location), titleRoles: roles(strings.Fields(title)),
	}
}

func (candidate *profile) description() {
	if candidate.hasDescription {
		return
	}
	candidate.hasDescription = true
	if candidate.ad.Description == nil {
		return
	}
	candidate.text = []rune(normalized(*candidate.ad.Description))
	candidate.counts = make(map[rune]int)
	for _, letter := range prefix(candidate.text) {
		candidate.counts[letter]++
	}
}

func (candidate *profile) wording() {
	if candidate.hasWording {
		return
	}
	candidate.hasWording = true
	tokens := strings.Fields(string(candidate.text))
	candidate.textRoles = roles(tokens)
	candidate.phrases = make(map[[phraseWords]string]bool)
	for i := 0; i+phraseWords <= len(tokens); i++ {
		candidate.phrases[[phraseWords]string(tokens[i:])] = true
	}
}

func (candidate *profile) sameRole(other *profile) bool {
	if candidate.level != other.level {
		return false
	}
	if len(candidate.titleRoles) > 0 || len(other.titleRoles) > 0 {
		return maps.Equal(candidate.titleRoles, other.titleRoles)
	}
	candidate.wording()
	other.wording()
	return maps.Equal(candidate.textRoles, other.textRoles)
}
