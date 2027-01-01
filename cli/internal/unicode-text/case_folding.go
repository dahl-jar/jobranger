package unicodetext

import (
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

func Fold(text string) string {
	return norm.NFC.String(cases.Fold().String(text))
}
