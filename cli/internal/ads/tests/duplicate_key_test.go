package adstests

import (
	"fmt"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
)

func TestShouldStripOnlyTrailingWords(t *testing.T) {
	t.Parallel()
	if got := ads.DuplicateKey("AS Org AS ANS", "Gas SF ASA"); got != "as org:gas" {
		t.Errorf("DuplicateKey = %q, want as org:gas", got)
	}
	if got := ads.DuplicateKey("AS", ""); got != ":" {
		t.Errorf("DuplicateKey = %q, want colon", got)
	}
}

func TestShouldSplitOnEveryKeySpace(t *testing.T) {
	t.Parallel()
	const spaces = "\t\n\v\f\r\x1c\x1d\x1e\x1f \u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005" +
		"\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"
	for _, letter := range spaces {
		t.Run(fmt.Sprintf("should split on %U", letter), func(t *testing.T) {
			t.Parallel()
			space := string(letter)
			if got := ads.DuplicateKey(space+"Æ"+space+space+"B"+space, "C"+space+"D"); got != "æ b:c d" {
				t.Errorf("DuplicateKey = %q, want æ b:c d", got)
			}
		})
	}
}

func TestShouldKeepNonspaceBoundaries(t *testing.T) {
	t.Parallel()
	const want = "\ufeffa\u200b:i\u0307ς"
	if got := ads.DuplicateKey("\ufeffA\u200b", "İΣ"); got != want {
		t.Errorf("DuplicateKey = %q, want %q", got, want)
	}
}
