package matching

import (
	"regexp"
	"strings"
)

var (
	requiredDegree    = regexp.MustCompile(`\b(?:requires?|requiring|must have)\b[^.]{0,100}\bmaster'?s? degree`)
	relevantDegree    = regexp.MustCompile(`\bwith (?:a )?relevant master'?s? degree`)
	degreeAlternative = regexp.MustCompile(`\bbachelor|\bundergraduate|\bequivalent|\bpreferred|\bdesirable|\boptional|\bnot (?:required|mandatory|necessary)|\bnot require|n't require`)
)

func demandsMaster(summary string) bool {
	sentences := strings.FieldsFunc(summary, func(char rune) bool { return strings.ContainsRune(".!?;", char) })
	for _, sentence := range sentences {
		var mapped strings.Builder
		for _, char := range sentence {
			mapped.WriteByte(patternLetter(char))
			if char > maxBMP {
				mapped.WriteByte('!')
			}
		}
		text := mapped.String()
		if (requiredDegree.MatchString(text) || relevantDegree.MatchString(text)) && !degreeAlternative.MatchString(text) {
			return true
		}
	}
	return false
}
