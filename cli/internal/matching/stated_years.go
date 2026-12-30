package matching

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

type statedYears struct {
	years  int
	phrase string
	found  bool
}

const (
	waiverWords      = `(?:men|but) (?:dette|det|this|it|that) (?:er|is) (?:ikke|not) (?:et |a |an )?(?:absolutt |absolute |hard |strict )?(?:krav|requirement|required)\b`
	juniorPrefix     = "junior"
	companyThreshold = 15
	maxBMP           = 0xffff
	juniorGap        = 3
	verbGap          = 2
	welcomeLength    = 4 + 2*juniorGap
	numberWords      = `(?:[0-9]{1,2}|en|ett|to|tre|fire|fem|seks|sju|syv|Atte|ni|ti|one|two|three|four|five|six|seven|eight|nine|ten)`
	quantityWords    = ` (?:(?:over|mer enn|more than|til sammen|samlet|hele) )*$`
)

var writtenNumbers = map[string]int{
	"en": 1, "ett": 1, "one": 1, "to": 2, "two": 2, "tre": 3, "three": 3,
	"fire": 4, "four": 4, "fem": 5, "five": 5, "seks": 6, "six": 6,
	"sju": 7, "syv": 7, "seven": 7, "Atte": 8, "eight": 8, "ni": 9, "nine": 9, "ti": 10, "ten": 10,
}

var (
	yearPhrase       = regexp.MustCompile(`\b(?:(?:min(?:\.|imum(?: of)?)?|minst|at least) (` + numberWords + `)(?: ?- ?` + numberWords + `)?\+?|([0-9]{1,2}) ?(?:\+|- ?[0-9]{1,2})) ?(?:Ars|Ar|years|year|yrs)(?:'|\b)(?: \S+){0,3}? (?:\S*erfaring|experience)`)
	minimumNumber    = regexp.MustCompile(`(?i)^min\.[ \t]+(?:` + strings.Replace(numberWords, "Atte", "åtte", 1) + `)(?:\b|års?|years?|yrs)`)
	itemSplit        = regexp.MustCompile(`[\r\n•·▪●◦]|[.!?;][ \t]`)
	graduateRoute    = regexp.MustCompile(`\b(?:nyutdannede?|new graduates?|recent graduates?)\b`)
	windowEnd        = regexp.MustCompile(`erfaring|kompetanse|kunnskap|kjennskap|experience|knowledge|, (?:og|and|men|but)\b`)
	softHeading      = regexp.MustCompile(`\bvi ser gjerne at du(?: har)?\b`)
	preferenceWord   = regexp.MustCompile(`\b(?:fordel|Onskelig|preferred|desirable|advantage|a plus|nice to have)\b`)
	preferenceAdverb = regexp.MustCompile(`\b(?:gjerne|helst|preferably)\b`)
	equivalentRoute  = regexp.MustCompile(`\b(?:eller tilsvarende|or equivalent|kompensere|compensate)\b`)
	yearReference    = regexp.MustCompile(`\b(?:(?:useful|good|rough) (?:reference|guide|guideline)|veiledende|en pekepinn)\b`)
	yearWaiver       = regexp.MustCompile(`(?:, | \(| - | )` + waiverWords)
	nextWaiver       = regexp.MustCompile(`^` + waiverWords)
	conjunction      = regexp.MustCompile(`\b(?:og|and)\b`)
	withYears        = regexp.MustCompile(`^\W*(?:med|with)` + quantityWords)
	companyWords     = regexp.MustCompile(`\b(?:(?:er|har|kan|tilbyr|hjelper|leverer) vi|we (?:are|have|can|offer|help|deliver))\b`)
	companyHistory   = regexp.MustCompile(`\b(?:(?:vi|selskapet) har|(?:we|the company) (?:have|has))` + quantityWords)
	mentorOffer      = regexp.MustCompile(`\b(?:du fAr|fAr du|you (?:get|will (?:get|join))|you'll (?:get|join))\b`)
	mentorYears      = regexp.MustCompile(`\b(?:fadder|mentor|buddy|veileder|kolleg\w*|colleagues?|team) (?:med|with|som har|who has|who have)` + quantityWords)
	itemWord         = regexp.MustCompile(`\w+`)
	invitation       = regexp.MustCompile(`^(?:vurderer|oppfordrer|consider|welcome|encourage)$`)
)

func patternLetter(char rune) byte {
	char = unicodetext.PatternLetter(char)
	switch char {
	case '–':
		return '-'
	case '’':
		return '\''
	case '\u200c', '\u200d':
		return '_'
	}
	switch {
	case char >= 0 && char <= unicode.MaxASCII:
		return byte(char)
	case char <= maxBMP:
		if unicode.IsLetter(char) || unicode.In(char, unicode.Mn, unicode.Nd, unicode.Pc) {
			return '_'
		}
	}
	return '!'
}

func phraseText(text string) (string, []int) {
	var mapped strings.Builder
	mapped.Grow(len(text))
	offsets := make([]int, 0, len(text)+1)
	for offset, char := range text {
		offsets = append(offsets, offset)
		mapped.WriteByte(patternLetter(char))
	}
	return mapped.String(), append(offsets, len(text))
}

func findYears(text string) statedYears {
	text = norm.NFC.String(text)
	var best statedYears
	if graduateRoute.MatchString(strings.Map(func(char rune) rune { return rune(patternLetter(char)) }, text)) {
		return best
	}
	start := 0
	splits := itemSplit.FindAllStringIndex(text, -1)
	splits = append(splits, []int{len(text), len(text)})
	for i, split := range splits {
		if continuesMinimum(text, split[0]) {
			continue
		}
		part := text[start:split[0]]
		start = split[1]
		demand := itemYears(unicodetext.CollapseSpace(part), followingWaiver(text, splits[i:]))
		if demand.found && (!best.found || demand.years < best.years) {
			best = demand
		}
	}
	return best
}

func followingWaiver(text string, splits [][]int) bool {
	stop := splits[0][0]
	if len(splits) < 2 || text[stop] != '.' && text[stop] != '!' {
		return false
	}
	next := text[splits[0][1]:splits[1][0]]
	mapped, _ := phraseText(unicodetext.CollapseSpace(next))
	return nextWaiver.MatchString(mapped)
}

func continuesMinimum(text string, stop int) bool {
	begin := stop - len("min")
	return begin >= 0 && stop < len(text) && text[stop] == '.' && wordBoundary(text, begin) && minimumNumber.MatchString(text[begin:])
}

type yearWindow struct {
	stops [][]int
	start int
}

func (window *yearWindow) bounds(begin, finish, length int) (start, end int) {
	for len(window.stops) > 0 && window.stops[0][1] <= begin {
		window.start = window.stops[0][1]
		window.stops = window.stops[1:]
	}
	for _, stop := range window.stops {
		if stop[0] >= finish {
			return window.start, stop[0]
		}
	}
	return window.start, length
}

func itemYears(item string, waivedNext bool) statedYears {
	var best statedYears
	text, offsets := phraseText(item)
	phrases := yearPhrase.FindAllStringSubmatchIndex(text, -1)
	if len(phrases) == 0 {
		return best
	}
	clues := readClues(text, waivedNext)
	window := yearWindow{stops: windowEnd.FindAllStringIndex(text, -1)}
	for _, phrase := range phrases {
		begin, finish := phrase[0], phrase[1]
		start, end := window.bounds(begin, finish, len(text))
		years, ok := yearNumber(text[max(phrase[2], phrase[4]):max(phrase[3], phrase[5])])
		if !ok || years > companyThreshold || best.found && years >= best.years {
			continue
		}
		lead, tail := text[start:begin], text[finish:end]
		if clues.skips(lead, start, finish, end) || optionalYears(lead, tail) || companyYears(lead, tail, start) {
			continue
		}
		best = statedYears{years: years, phrase: item[offsets[begin]:offsets[finish]], found: true}
	}
	return best
}

func yearNumber(mapped string) (int, bool) {
	if mapped != "" && mapped[0] >= '0' && mapped[0] <= '9' {
		years, err := strconv.Atoi(mapped)
		return years, err == nil
	}
	years, ok := writtenNumbers[mapped]
	return years, ok
}

type itemClues struct {
	offerEnd, welcomeStart int
	hasOffer, hasWelcome   bool
	waivers                [][]int
	conjunctions           [][]int
}

func readClues(text string, waivedNext bool) itemClues {
	var clues itemClues
	if offer := mentorOffer.FindStringIndex(text); offer != nil {
		clues.offerEnd, clues.hasOffer = offer[1], true
	}
	clues.welcomeStart, clues.hasWelcome = lastWelcome(text)
	clues.waivers = yearWaiver.FindAllStringIndex(text, -1)
	if waivedNext {
		clues.waivers = append(clues.waivers, []int{len(text), len(text)})
	}
	if len(clues.waivers) > 0 {
		clues.conjunctions = conjunction.FindAllStringIndex(text, -1)
	}
	return clues
}

func lastWelcome(text string) (int, bool) {
	spans := itemWord.FindAllStringIndex(text, -1)
	for i, span := range slices.Backward(spans) {
		word := text[span[0]:span[1]]
		if word != "vi" && word != "we" && word != "vurderer" && word != "oppfordrer" {
			continue
		}
		if i > 0 {
			previous := text[spans[i-1][0]:spans[i-1][1]]
			if previous == "ikke" || previous == "not" {
				continue
			}
		}
		if welcomesJuniors(invitationWords(text, spans[i:])) {
			return span[0], true
		}
	}
	return 0, false
}

func invitationWords(text string, spans [][]int) []string {
	words := make([]string, 0, welcomeLength)
	for i, span := range spans[:min(len(spans), welcomeLength)] {
		word := text[span[0]:span[1]]
		if word == "ikke" || word == "not" || i > 0 && text[spans[i-1][1]:span[0]] != " " {
			break
		}
		words = append(words, word)
	}
	return words
}

func welcomesJuniors(words []string) bool {
	if len(words) < 3 {
		return false
	}
	if words[0] == "vurderer" || words[0] == "oppfordrer" {
		return words[1] == "vi" && mentionsJuniors(words[2:])
	}
	if words[0] == "vi" && words[1] == "Onsker" && juniorWelcome(words[2:]) {
		return true
	}
	return invitesJuniors(words[1:])
}

func invitesJuniors(afterSubject []string) bool {
	for i, word := range afterSubject[:min(len(afterSubject), verbGap+1)] {
		if word == "du" || word == "you" {
			break
		}
		if invitation.MatchString(word) && mentionsJuniors(afterSubject[i+1:]) {
			return true
		}
	}
	return false
}

func juniorWelcome(words []string) bool {
	for i, word := range words[:min(len(words), juniorGap+1)] {
		after := words[i+1:]
		if strings.HasPrefix(word, juniorPrefix) && slices.Contains(after[:min(len(after), juniorGap+1)], "velkommen") {
			return true
		}
	}
	return false
}

func mentionsJuniors(words []string) bool {
	return slices.ContainsFunc(words[:min(len(words), juniorGap+1)], func(word string) bool {
		return strings.HasPrefix(word, juniorPrefix)
	})
}

func optionalYears(lead, tail string) bool {
	soft := softHeading.ReplaceAllString(lead, " ")
	return preferenceWord.MatchString(soft) || preferenceWord.MatchString(tail) || preferenceAdverb.MatchString(soft) || equivalentRoute.MatchString(tail) || yearReference.MatchString(tail)
}

func companyYears(lead, tail string, start int) bool {
	return companyHistory.MatchString(lead) || start == 0 && withYears.MatchString(lead) && companyWords.MatchString(tail)
}

func (clues *itemClues) waived(finish, end int) bool {
	for len(clues.waivers) > 0 && clues.waivers[0][0] < finish {
		clues.waivers = clues.waivers[1:]
	}
	if len(clues.waivers) == 0 || clues.waivers[0][0] > end {
		return false
	}
	for len(clues.conjunctions) > 0 && clues.conjunctions[0][0] < finish {
		clues.conjunctions = clues.conjunctions[1:]
	}
	return len(clues.conjunctions) == 0 || clues.conjunctions[0][0] >= clues.waivers[0][0]
}

func (clues *itemClues) skips(lead string, start, finish, end int) bool {
	if clues.waived(finish, end) {
		return true
	}
	if clues.hasWelcome && clues.welcomeStart >= finish {
		return true
	}
	if !clues.hasOffer {
		return false
	}
	mentor := mentorYears.FindStringIndex(lead)
	return mentor != nil && clues.offerEnd <= start+mentor[0]
}

func applyStatedYears(match Match, title string, description *string, limits config.Limits) Match {
	text := title + "\n"
	if description != nil {
		text += *description
	}
	demand := findYears(text)
	if !demand.found {
		return match
	}
	years := float64(demand.years)
	if match.RequiredYears == nil || *match.RequiredYears < years {
		match.RequiredYears = &years
	}
	limit, limited := MaxYears(limits)
	if !limited || years <= limit {
		return match
	}
	stated := yearCount(years)
	match.Status = unsuitableStatus
	match.Reason = cleanText("The ad asks for at least " + stated + " of experience: \"" + demand.phrase + "\". The search accepts at most " + yearCount(limit) + ".")
	blocker := cleanText("Candidate does not have " + stated + " of experience")
	blockers := []string{blocker}
	for _, entry := range match.Blockers {
		if entry != blocker {
			blockers = append(blockers, entry)
		}
		if len(blockers) == itemLimit {
			break
		}
	}
	match.Blockers = blockers
	return match
}
