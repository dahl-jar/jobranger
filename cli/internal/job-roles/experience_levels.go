package jobroles

import "slices"

const (
	Junior     = "junior"
	Mid        = "mid"
	Senior     = "senior"
	Lead       = "lead"
	NoLevel    = "none"
	ZeroToOne  = "0-1"
	OneToThree = "1-3"
	ThreeToSix = "3-6"
	ErrorLabel = "error"
)

func Levels() []string {
	return []string{Junior, Mid, Senior, Lead, NoLevel}
}

func YearBands() []string {
	return []string{ZeroToOne, OneToThree, ThreeToSix, "6+"}
}

func LevelOf(label string) (string, bool) {
	if label == ErrorLabel {
		return NoLevel, true
	}
	if slices.Contains(Levels(), label) {
		return label, true
	}
	return "", false
}
