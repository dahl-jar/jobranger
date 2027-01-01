package duplicateadstests

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	duplicateads "github.com/dahl-jar/jobranger/cli/internal/duplicate-ads"
)

func TestShouldMatchSequenceScores(t *testing.T) {
	t.Parallel()
	contents, err := os.ReadFile("../../../../dotnet/cli/tests/Jobranger.Cli.Tests/TestData/Text/sequence-match.json")
	if err != nil {
		t.Fatal(err)
	}
	var pairs []struct {
		Left  string  `json:"a"`
		Right string  `json:"b"`
		Ratio float64 `json:"ratio"`
	}
	if err := json.Unmarshal(contents, &pairs); err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 64 {
		t.Fatalf("reference pairs = %d, want 64", len(pairs))
	}
	withoutPopularityFilter := map[int]float64{
		11: 0.9950248756218906, 12: 0.9966666666666667, 13: 0.99, 20: 0.7714987714987716,
		22: 0.6057692307692307, 33: 0.7901234567901234, 35: 0.6600496277915633,
		42: 0.7161125319693095, 43: 0.6768447837150128, 54: 0.6794425087108014, 60: 0.6757215619694398,
	}
	for i, pair := range pairs {
		t.Run(fmt.Sprintf("should match the reference score for pair %d", i), func(t *testing.T) {
			t.Parallel()
			want := pair.Ratio
			if adjusted, ok := withoutPopularityFilter[i]; ok {
				want = adjusted
			}

			score := duplicateads.TextSimilarity(pair.Left, pair.Right)

			if score != want {
				t.Errorf("score = %v, want %v", score, want)
			}
		})
	}
}

func TestShouldPreferEarliestBlock(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		left, right string
		want        float64
	}{
		{"tide", "diet", 0.25}, {"diet", "tide", 0.5}, {"abab", "acac", 0.5}, {"åa", "åb", 0.5},
	} {
		t.Run(fmt.Sprintf("should score %g for %s vs %s", tc.want, tc.left, tc.right), func(t *testing.T) {
			t.Parallel()

			score := duplicateads.TextSimilarity(tc.left, tc.right)

			if score != tc.want {
				t.Errorf("score = %v, want %v", score, tc.want)
			}
		})
	}
}

func TestShouldLimitBothTexts(t *testing.T) {
	t.Parallel()
	letters := make([]rune, 19999)
	for i := range letters {
		letters[i] = '一' + rune(i)
	}
	prefix := string(letters)
	for _, tc := range []struct {
		left, right string
		want        float64
	}{
		{"ab", "ac", 1}, {"ba", "ca", 0.99995},
	} {
		t.Run(fmt.Sprintf("should score %g for %s vs %s", tc.want, tc.left, tc.right), func(t *testing.T) {
			t.Parallel()

			score := duplicateads.TextSimilarity(prefix+tc.left, prefix+tc.right)

			if score != tc.want {
				t.Errorf("score = %v, want %v", score, tc.want)
			}
		})
	}
}
