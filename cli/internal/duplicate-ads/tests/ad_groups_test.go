package duplicateadstests

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	duplicateads "github.com/dahl-jar/jobranger/cli/internal/duplicate-ads"
)

func vacancy(id string) ads.Ad {
	return ads.Ad{ID: id, Company: "Acme", Title: "Dev", Location: "Oslo"}
}

func pair(leftTitle, rightTitle, leftText, rightText string) []ads.Ad {
	left, right := vacancy("a"), vacancy("b")
	left.Title, right.Title = leftTitle, rightTitle
	left.Description, right.Description = &leftText, &rightText
	return []ads.Ad{left, right}
}

func ids(items []ads.Ad) string {
	var result strings.Builder
	for _, item := range items {
		result.WriteString(item.ID)
	}
	return result.String()
}

func wantGroups(t *testing.T, groups [][]ads.Ad, want string) {
	t.Helper()
	var members []string
	for _, group := range groups {
		members = append(members, ids(group))
	}
	if grouped := strings.Join(members, "|"); grouped != want {
		t.Errorf("groups = %q, want %q", grouped, want)
	}
}

func wantReport(t *testing.T, remaining []ads.Ad, covered []string, wantRemaining, wantCovered string) {
	t.Helper()
	if kept, seen := ids(remaining), strings.Join(covered, ""); kept != wantRemaining || seen != wantCovered {
		t.Errorf("remaining %q covered %q, want %q and %q", kept, seen, wantRemaining, wantCovered)
	}
}

func differentVacancies() []ads.Ad {
	left, right := vacancy("a"), vacancy("b")
	left.URL = "HTTPS://X.test/a/?utm_source=z#top"
	right.URL = "https://x.test/a"
	right.Company, right.Title, right.Location = "Other", "Builder", "Bergen"
	return []ads.Ad{left, right}
}

func TestShouldGroupByAddress(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, left, right, want string }{
		{"should group despite tracking parameters", "HTTPS://X.test/a/?utm_source=z#top", "https://x.test/a", "ab"},
		{"should separate ads without addresses", "", "", "a|b"},
		{"should separate different job IDs", "https://x.test/a?id=1", "https://x.test/a?id=2", "a|b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := differentVacancies()
			items[0].URL, items[1].URL = tc.left, tc.right

			groups := duplicateads.Groups(items)

			wantGroups(t, groups, tc.want)
		})
	}
}

func TestShouldIgnoreAddressForReports(t *testing.T) {
	t.Parallel()
	items := differentVacancies()

	remaining, covered := duplicateads.SplitReported(items[1:], items[:1])

	wantReport(t, remaining, covered, "b", "")
}

func TestShouldUseFirstHead(t *testing.T) {
	t.Parallel()
	items := []ads.Ad{vacancy("c"), vacancy("b"), vacancy("a"), vacancy("d")}
	items[0].Location, items[1].Location, items[3].Location = "", "Bergen", "Bergen"

	groups := duplicateads.Groups(items)

	wantGroups(t, groups, "ac|bd")
	if ids(items) != "cbad" {
		t.Errorf("input order = %q", ids(items))
	}
}

func TestShouldPreferEarlierCompany(t *testing.T) {
	t.Parallel()
	items := []ads.Ad{vacancy("a"), vacancy("b"), vacancy("c")}
	items[1].Company, items[2].Company = "Other", "Acme North"
	items[1].URL, items[2].URL = "https://x.test/job", "https://x.test/job"

	groups := duplicateads.Groups(items)

	wantGroups(t, groups, "ac|b")
}

func TestShouldKeepReportOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name               string
		reported           []ads.Ad
		remaining, covered string
	}{
		{"should preserve order in both lists", []ads.Ad{vacancy("a")}, "db", "ce"}, {"should keep all ads in order", nil, "dcbe", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := []ads.Ad{vacancy("d"), vacancy("c"), vacancy("b"), vacancy("e")}
			items[0].Location, items[2].Location = "Bergen", "Bergen"

			remaining, covered := duplicateads.SplitReported(items, tc.reported)

			wantReport(t, remaining, covered, tc.remaining, tc.covered)
			if ids(items) != "dcbe" {
				t.Errorf("input order = %q", ids(items))
			}
		})
	}
}

func TestShouldRespectTextFloor(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, letter   string
		length, shared int
		want           string
	}{
		{"should group at half similarity", "a", 120, 60, "ab"},
		{"should separate below half similarity", "a", 120, 59, "a|b"},
		{"should group short descriptions", "a", 119, 0, "ab"},
		{"should group short Unicode descriptions", "ø", 119, 0, "ab"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := pair("Dev", "Dev", strings.Repeat(tc.letter, tc.length), strings.Repeat("a", tc.shared)+strings.Repeat("b", 120-tc.shared))

			groups := duplicateads.Groups(items)

			wantGroups(t, groups, tc.want)
		})
	}
}

func TestShouldRejectReorderedText(t *testing.T) {
	t.Parallel()
	first, second, third := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	items := pair("Dev", "Dev", first+second+third, third+second+first)

	groups := duplicateads.Groups(items)

	wantGroups(t, groups, "a|b")
}

func copies(shared int) []ads.Ad {
	return pair("Dev", "Builder", strings.Repeat("a", 200), strings.Repeat("a", shared)+strings.Repeat("b", 200-shared))
}

func TestShouldRequireCopyScore(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		shared int
		want   string
	}{{184, "ab"}, {183, "a|b"}} {
		t.Run(fmt.Sprintf("should return %s for %d shared letters", tc.want, tc.shared), func(t *testing.T) {
			t.Parallel()
			items := copies(tc.shared)

			groups := duplicateads.Groups(items)

			wantGroups(t, groups, tc.want)
		})
	}
}

func TestShouldExcludeCopiesFromReports(t *testing.T) {
	t.Parallel()
	items := copies(184)

	remaining, covered := duplicateads.SplitReported(items[1:], items[:1])

	wantReport(t, remaining, covered, "b", "")
}

func TestShouldRequireMatchingRoles(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ left, right, want string }{
		{"Javautvikler", "Java-utvikler", "ab"},
		{"Javautvikler", "Kotlinutvikler", "a|b"},
		{"Go", "Golang", "a|b"},
		{"Senior Dev", "Dev", "a|b"},
		{"Java", "Dev", "a|b"},
	} {
		t.Run("should group as "+tc.want+" for "+tc.left+" vs "+tc.right, func(t *testing.T) {
			t.Parallel()
			text := strings.Repeat("a", 120)
			items := pair(tc.left, tc.right, text, text)

			groups := duplicateads.Groups(items)

			wantGroups(t, groups, tc.want)
		})
	}
}

func TestShouldUseDescriptionRoles(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ prefix, want string }{{"", "a|b"}, {"Java ", "ab"}} {
		t.Run("should group as "+tc.want+" for "+tc.prefix+"Dev", func(t *testing.T) {
			t.Parallel()
			text := strings.Repeat("a", 150)
			items := pair(tc.prefix+"Dev", tc.prefix+"Builder", text+" android", text+" ios")

			groups := duplicateads.Groups(items)

			wantGroups(t, groups, tc.want)
		})
	}
}

func TestShouldUseDistinctPhrases(t *testing.T) {
	t.Parallel()
	words := make([]string, 14)
	for i := range words {
		words[i] = fmt.Sprintf("%010d", i+1)
	}
	for _, tc := range []struct {
		name               string
		keep               int
		remaining, covered string
	}{
		{"should keep an ad with a replaced word", 13, "b", ""}, {"should cover an ad with an appended word", 14, "", "b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			items := pair("Dev", "Builder", strings.Join(words, " "), strings.Join(words[:tc.keep], " ")+" 9999999999")

			remaining, covered := duplicateads.SplitReported(items[1:], items[:1])

			wantReport(t, remaining, covered, tc.remaining, tc.covered)
		})
	}
}

func TestShouldKeepEqualKeys(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ left, right, title string }{
		{"Norway Group AS", "Norway Group AS", "Dev"}, {"Acme AS", "Acme", "Dev AS"},
	} {
		t.Run("should group equal keys for "+tc.left, func(t *testing.T) {
			t.Parallel()
			items := []ads.Ad{vacancy("a"), vacancy("b")}
			items[0].Company, items[1].Company, items[0].Title = tc.left, tc.right, tc.title

			groups := duplicateads.Groups(items)

			wantGroups(t, groups, "ab")
		})
	}
}

func finnProse(b *testing.B) string {
	b.Helper()
	contents, err := os.ReadFile("../../../../dotnet/cli/tests/Jobranger.Cli.Tests/TestData/Sources/finn_ad.html")
	if err != nil {
		b.Fatal(err)
	}
	_, script, _ := strings.Cut(string(contents), `<script type="application/ld+json">`)
	payload, _, _ := strings.Cut(script, "</script>")
	var posting struct {
		Job struct {
			Description string `json:"description"`
		} `json:"script:ld+json"`
	}
	if err := json.Unmarshal([]byte(payload), &posting); err != nil {
		b.Fatal(err)
	}
	prose := regexp.MustCompile("<[^>]+>").ReplaceAllString(posting.Job.Description, " ")
	letters := []rune(strings.Join(strings.Fields(prose), " ") + " ")
	if len(letters) < 2 {
		b.Fatal("missing Finn description")
	}
	return string(slices.Repeat(letters, 6000/len(letters)+1)[:6000])
}

func BenchmarkGroups(b *testing.B) {
	text := finnProse(b)
	words := strings.Fields(text)
	for i := 29; i < len(words); i += 30 {
		words[i] += "z"
	}
	edited := strings.Join(words, " ")
	pairs := make([][]ads.Ad, 100)
	for i := range pairs {
		pairs[i] = pair("Dev", "Dev", text, edited)
	}
	for b.Loop() {
		for _, items := range pairs {
			groups := duplicateads.Groups(items)
			if len(groups) != 1 || ids(groups[0]) != "ab" {
				b.Fatalf("expected one group containing a and b, got %d groups", len(groups))
			}
		}
	}
}
