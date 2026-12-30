package matching

import (
	"regexp"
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
	juniorPrefix     = "junior"
	companyThreshold = 15
	maxBMP           = 0xffff
	juniorGap        = 3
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
	yearWaiver       = regexp.MustCompile(`, (?:men|but) (?:dette|det|this|it|that) (?:er|is) (?:ikke|not) (?:et |a |an )?(?:absolutt |absolute |hard |strict )?(?:krav|requirement|required)\b`)
	withYears        = regexp.MustCompile(`\b(?:med|with)` + quantityWords)
	companyWords     = regexp.MustCompile(`\b(?:(?:er|har|kan|tilbyr|hjelper|leverer) vi|we (?:are|have|can|offer|help|deliver))\b`)
	companyHistory   = regexp.MustCompile(`\b(?:(?:vi|selskapet) har|(?:we|the company) (?:have|has))` + quantityWords)
	mentorOffer      = regexp.MustCompile(`\b(?:du fAr|fAr du|you (?:get|will (?:get|join))|you'll (?:get|join))\b`)
	mentorYears      = regexp.MustCompile(`\b(?:fadder|mentor|buddy|veileder|kolleg\w*|colleagues?|team) (?:med|with|som har|who has|who have)` + quantityWords)
	itemWord         = regexp.MustCompile(`\w+`)
	invitation       = regexp.MustCompile(`^(?:vurderer|velkommen|oppfordrer|consider|welcome|encourage)$`)
	response         = regexp.MustCompile(`^(?:velkommen|velkomne|oppfordres|sOke|welcome|encouraged|apply)$`)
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
	for _, split := range append(splits, []int{len(text), len(text)}) {
		if continuesMinimum(text, split[0]) {
			continue
		}
		part := text[start:split[0]]
		start = split[1]
		demand := itemYears(unicodetext.CollapseSpace(part))
		if demand.found && (!best.found || demand.years < best.years) {
			best = demand
		}
	}
	return best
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

func itemYears(item string) statedYears {
	var best statedYears
	text, offsets := phraseText(item)
	phrases := yearPhrase.FindAllStringSubmatchIndex(text, -1)
	if len(phrases) == 0 {
		return best
	}
	clues := readClues(text)
	window := yearWindow{stops: windowEnd.FindAllStringIndex(text, -1)}
	for _, phrase := range phrases {
		begin, finish := phrase[0], phrase[1]
		start, end := window.bounds(begin, finish, len(text))
		years, ok := yearNumber(text[max(phrase[2], phrase[4]):max(phrase[3], phrase[5])])
		if !ok || years > companyThreshold || best.found && years >= best.years {
			continue
		}
		lead, tail := text[start:begin], text[finish:end]
		if clues.skips(lead, start, finish) || optionalYears(lead, tail) || companyYears(lead, tail) {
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
	offerEnd, waiverStart int
	hasOffer, hasWaiver   bool
}

func readClues(text string) itemClues {
	var clues itemClues
	if offer := mentorOffer.FindStringIndex(text); offer != nil {
		clues.offerEnd, clues.hasOffer = offer[1], true
	}
	clues.waiverStart, clues.hasWaiver = lastWelcome(text)
	for _, waiver := range yearWaiver.FindAllStringIndex(text, -1) {
		clues.waiverStart = max(clues.waiverStart, waiver[0])
		clues.hasWaiver = true
	}
	return clues
}

func lastWelcome(text string) (int, bool) {
	words := itemWord.FindAllStringIndex(text, -1)
	latest, found := 0, false
	firstAllowed := 0
	for right, span := range words {
		word := text[span[0]:span[1]]
		if word == "ikke" || word == "not" {
			firstAllowed = right + 2
			continue
		}
		junior, reply := strings.HasPrefix(word, juniorPrefix), response.MatchString(word)
		if !junior && !reply {
			continue
		}
		for left := right - 1; left >= max(firstAllowed, right-juniorGap-1); left-- {
			if text[words[left][1]:words[left+1][0]] != " " {
				break
			}
			previous := text[words[left][0]:words[left][1]]
			if welcomePair(previous, junior, reply) {
				latest, found = max(latest, words[left][0]), true
				break
			}
		}
	}
	return latest, found
}

func optionalYears(lead, tail string) bool {
	soft := softHeading.ReplaceAllString(lead, " ")
	return preferenceWord.MatchString(soft) || preferenceWord.MatchString(tail) || preferenceAdverb.MatchString(soft) || equivalentRoute.MatchString(tail) || yearReference.MatchString(tail)
}

func companyYears(lead, tail string) bool {
	return companyHistory.MatchString(lead) || withYears.MatchString(lead) && companyWords.MatchString(tail)
}

func (clues itemClues) skips(lead string, start, finish int) bool {
	if clues.hasWaiver && clues.waiverStart >= finish {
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

func welcomePair(previous string, junior, reply bool) bool {
	return junior && invitation.MatchString(previous) || reply && strings.HasPrefix(previous, juniorPrefix)
}
