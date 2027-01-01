package matchingtests

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

type yearsCase struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description *string  `json:"description"`
	Bands       []string `json:"bands"`
	AIYears     *float64 `json:"model_years"`
	StatedYears *float64 `json:"stated_years"`
	Phrase      *string  `json:"phrase"`
	Status      string   `json:"status"`
	Years       *float64 `json:"years"`
}

func TestShouldMatchEveryYearsCase(t *testing.T) {
	t.Parallel()
	var rows []yearsCase

	readFixture(t, "../../../../messages/fixtures/matching/years_cases.json", &rows)

	if len(rows) != 53 {
		t.Fatalf("got %d rows, want 53", len(rows))
	}

	ids := make(map[string]bool)
	for _, row := range rows {
		if row.ID == "" || ids[row.ID] {
			t.Fatalf("invalid or repeated id %q", row.ID)
		}
		ids[row.ID] = true

		t.Run(row.ID, func(t *testing.T) {
			t.Parallel()
			var changes []string
			if row.AIYears != nil {
				changes = modelYears(*row.AIYears)
			}
			answer := requireYearsAnswer(t, changes...)
			candidate, limits := yearsCandidate(), yearsLimits(row.Bands...)

			got, ok := matching.Classify(answer, row.Title, row.Description, candidate, limits, yearsVersion)

			if !ok {
				t.Fatal("classification rejected")
			}
			if got.Match.Status != row.Status || !equalRequiredYears(got.Match.RequiredYears, row.Years) {
				t.Errorf("got %+v, want status %q and years %v", got.Match, row.Status, row.Years)
			}

			plain := requireYearsAnswer(t)
			strict := yearsLimits("0-1")

			stated, accepted := matching.Classify(plain, row.Title, row.Description, candidate, strict, yearsVersion)

			if !accepted {
				t.Fatal("classification rejected")
			}
			checkStatedYears(t, stated, row)
		})
	}
}

func checkStatedYears(t *testing.T, stated matching.Classification, row yearsCase) {
	t.Helper()
	if row.StatedYears == nil && row.Phrase == nil {
		checkNoDemand(t, stated)
		return
	}
	if row.StatedYears == nil || row.Phrase == nil {
		t.Fatal("incomplete stated years pair")
	}
	checkDemand(t, stated, *row.StatedYears, *row.StatedYears, *row.Phrase)
}

func equalRequiredYears(actual, expected *float64) bool {
	return actual == expected || actual != nil && expected != nil && *actual == *expected
}

func modelYears(years float64) []string {
	return []string{`"required_experience_years": null`, fmt.Sprintf(`"required_experience_years": %g`, years)}
}

func yearsVisibility(result matching.Classification) matching.HiddenReason {
	version := yearsVersion
	ad := ads.Ad{
		Label: &result.Label, IsProgrammingJob: &result.IsProgrammingJob,
		Summary: result.Summary, RequiresMaster: result.RequiresMaster, DisplayTitle: result.DisplayTitle,
		RoleType: result.RoleType, Technologies: result.Technologies, Requirements: result.Requirements,
		Assessment: result.Assessment, AssessmentVersion: &version,
	}
	targets := config.Targets{Subfields: []string{"backend"}, Limits: yearsLimits("0-1")}
	return matching.Rate(ad).HiddenReason(version, targets)
}

func checkNoDemand(t *testing.T, result matching.Classification) {
	t.Helper()
	match := result.Match
	hidden := yearsVisibility(result)
	if match.RequiredYears != nil || match.Status != "strong" || match.Reason != "fit" || len(match.Blockers) != 0 || hidden != "" {
		t.Errorf("want visible strong match without demand, got %+v hidden=%q", match, hidden)
	}
}

func checkDemand(t *testing.T, result matching.Classification, required, stated float64, phrase string, extra ...string) {
	t.Helper()
	reason := fmt.Sprintf(`The ad asks for at least %g years of experience: "%s". The search accepts at most 1 year.`, stated, phrase)
	blockers := append([]string{fmt.Sprintf("Candidate does not have %g years of experience", stated)}, extra...)
	match := result.Match
	hidden := yearsVisibility(result)
	if match.RequiredYears == nil || *match.RequiredYears != required || match.Status != "unsuitable" || hidden != matching.Years || match.Reason != reason || !slices.Equal(match.Blockers, blockers) {
		t.Errorf("got %+v hidden=%q, want unsuitable hidden for %g years, %q, %q", match, hidden, required, reason, blockers)
	}
}

type yearAd struct {
	name   string
	text   string
	years  float64
	phrase string
}

func checkYearAds(t *testing.T, result matching.Classification, tc yearAd) {
	t.Helper()
	if tc.phrase != "" && tc.years == 0 {
		match := result.Match
		hidden := yearsVisibility(result)
		if match.RequiredYears == nil || *match.RequiredYears != 0 || match.Status != "strong" || match.Reason != "fit" || len(match.Blockers) != 0 || hidden != "" {
			t.Errorf("want visible strong match with zero years, got %+v hidden=%q", match, hidden)
		}
		return
	}
	if tc.phrase == "" {
		checkNoDemand(t, result)
		return
	}
	checkDemand(t, result, tc.years, tc.years, tc.phrase)
}

func TestShouldReadExperienceDemands(t *testing.T) {
	t.Parallel()
	for _, tc := range slices.Concat(experienceAds(), minimumAds(), sentenceAds(), waiverAds(), juniorAds(), companyAds()) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			answer := requireYearsAnswer(t)
			candidate, limits := yearsCandidate(), yearsLimits("0-1")

			result, ok := matching.Classify(answer, "Developer", &tc.text, candidate, limits, yearsVersion)

			if !ok {
				t.Fatal("classification rejected")
			}
			checkYearAds(t, result, tc)
		})
	}
}

func experienceAds() []yearAd {
	return []yearAd{
		{"should ignore a rough reference range", "roughly 3–5 years of development experience is a useful reference, but we care more about...", 0, ""},
		{"should ignore a suggested minimum", "at least 3 years of development experience is a useful reference, but we care more about...", 0, ""},
		{"should ignore a waived senior minimum", "Kandidater med minst 5 års relevant erfaring vil bli vurdert som seniorutviklere, men dette er ikke et krav for å søke", 0, ""},
		{"should keep minimum before a separate waiver", "Kandidater med minst 5 års relevant erfaring ... vil bli vurdert som seniorutviklere, men dette er ikke et krav for å søke", 5, "minst 5 års relevant erfaring"},
		{"should ignore an absolute requirement waiver", "Minimum 5 års erfaring, men dette er ikke et absolutt krav", 0, ""},
		{"should ignore an english waiver", "Minimum 5 års erfaring, but this is not a hard requirement", 0, ""},
		{"should keep minimum despite a licence waiver", "Minimum 5 års erfaring Førerkort er ikke et krav", 5, "Minimum 5 års erfaring"},
		{"should ignore thirty years of company experience", "Med 30+ års erfaring innen IT er vi en trygg arbeidsgiver", 0, ""},
		{"should ignore minimum above fifteen years", "16-18 års erfaring", 0, ""},
		{"should ignore company history in a range", "Vi har 10-15 års erfaring med skyløsninger", 0, ""},
		{"should ignore experience offered by the employer", "With over 5+ years of experience we deliver", 0, ""},
		{"should ignore english company history", "The company has more than 5+ years of experience", 0, ""},
		{"should keep minimum of fifteen years", "15-20 års erfaring", 15, "15-20 års erfaring"},
		{"should require experience of the applicant", "Med minst 5 års erfaring er du den vi ser etter", 5, "minst 5 års erfaring"},
		{"should require experience for a developer vacancy", "Vi har behov for en utvikler med minst 5 års erfaring", 5, "minst 5 års erfaring"},
		{"should ignore experience of a buddy", "Du får en fadder med minst 10 års erfaring", 0, ""},
		{"should ignore experience of colleagues", "Du får kolleger med minst 5 års erfaring", 0, ""},
		{"should ignore experience of the team", "You'll join a team with at least 5 years of experience", 0, ""},
		{"should require experience for a mentor vacancy", "Vi søker en mentor med minst 5 års erfaring", 5, "minst 5 års erfaring"},
		{"should require experience working in a team", "You have worked in a team with at least 5 years of experience", 5, "at least 5 years of experience"},
		{"should keep team minimum in another sentence", "Du får hjelp. Team med minst 5 års erfaring", 5, "minst 5 års erfaring"},
		{"should waive minimum when juniors are considered", "Minst 5 års erfaring, men vi vurderer også juniorer", 0, ""},
		{"should keep minimum for a passive plural welcome", "Minst 5 års erfaring, juniorer er også velkomne", 5, "Minst 5 års erfaring"},
		{"should keep minimum despite excluding seniors", "Minst 5 års erfaring, juniorer er velkomne, men ikke seniorer", 5, "Minst 5 års erfaring"},
	}
}

func minimumAds() []yearAd {
	return []yearAd{
		{"should quote first minimum across sentences", "Minst 3 års erfaring. Minimum 3 års erfaring", 3, "Minst 3 års erfaring"},
		{"should keep minimum before an optional skill", "Minst 3 års erfaring, og Kafka er en fordel", 3, "Minst 3 års erfaring"},
		{"should read nine years", "Minst 9 års erfaring", 9, "Minst 9 års erfaring"},
		{"should keep zero before a higher minimum", "0-2 års erfaring. Minst 5 års erfaring", 0, "0-2 års erfaring"},
		{"should ignore both waived demands", "Minst 3 års erfaring, men dette er ikke et krav, minst 5 års erfaring, men dette er ikke et krav", 0, ""},
		{"should keep minimum for a passive singular welcome", "Minst 5 års erfaring, juniorer er velkommen", 5, "Minst 5 års erfaring"},
		{"should allow three words before juniors", "Minst 5 års erfaring, we welcome one two three juniors", 0, ""},
		{"should keep minimum for supervising juniors", "Minst 5 års erfaring, og du veileder juniorer", 5, "Minst 5 års erfaring"},
		{"should keep minimum when juniors are excluded", "Minst 5 års erfaring, men vi vurderer ikke juniorer", 5, "Minst 5 års erfaring"},
		{"should keep minimum after a negated welcome", "Minst 5 års erfaring, we do not welcome juniors", 5, "Minst 5 års erfaring"},
		{"should keep minimum after a negated welcome with punctuation", "Minst 5 års erfaring, we do not: welcome juniors", 5, "Minst 5 års erfaring"},
		{"should keep minimum when juniors are unwelcome", "Minst 5 års erfaring, juniorer er ikke velkommen", 5, "Minst 5 års erfaring"},
		{"should keep minimum with four intervening words", "Minst 5 års erfaring, we welcome one two three four juniors", 5, "Minst 5 års erfaring"},
		{"should read english minimum after a period", "Min. 5 years of relevant experience", 5, "Min. 5 years of relevant experience"},
		{"should read norwegian minimum after a period", "min. 3 års erfaring", 3, "min. 3 års erfaring"},
		{"should read written number after a period", "Min. tre års erfaring", 3, "Min. tre års erfaring"},
		{"should ignore a word ending in min", "Admin. 5 years of experience", 0, ""},
		{"should ignore minutes before a new sentence", "Vi er her fra kl. 8 min. Du har 5 års erfaring", 0, ""},
		{"should ignore an optional abbreviated minimum", "Min. 5 years of experience is an advantage", 0, ""},
		{"should quote joined letters in the minimum", "Du ma\u030a ha minst 3 a\u030ars erfaring", 3, "minst 3 års erfaring"},
		{"should quote abbreviated minimum", "Min 5 years of relevant experience", 5, "Min 5 years of relevant experience"},
		{"should keep years attached to the number", "Minimum 3års relevant erfaring", 3, "Minimum 3års relevant erfaring"},
		{"should keep original case in a range", "MIN ÅTTE–ti ÅRS erfaring", 8, "MIN ÅTTE–ti ÅRS erfaring"},
		{"should ignore experience marked as an advantage", "Minst 5 års erfaringfordel", 0, ""},
		{"should quote first lowest minimum within a sentence", "Du får en fadder med minst 2 års erfaring. Minst 5 års erfaring og Min 3års erfaring og 3+ års erfaring", 3, "Min 3års erfaring"},
		{"should waive all minima for graduates", "Du får en fadder med minst 2 års erfaring. Minst 5 års erfaring og Min 3års erfaring og 3+ års erfaring. Nyutdannede", 0, ""},
	}
}

func TestShouldKeepAIYearsForMentorAds(t *testing.T) {
	t.Parallel()
	offer := "Du får en fadder med minst 10 års erfaring"
	answer := requireYearsAnswer(t, modelYears(3)...)
	candidate, limits := yearsCandidate(), yearsLimits("0-1")

	got, ok := matching.Classify(answer, "Developer", &offer, candidate, limits, yearsVersion)

	if !ok {
		t.Fatal("classification rejected")
	}
	match := got.Match
	if match.RequiredYears == nil || *match.RequiredYears != 3 || match.Status != "unsuitable" || match.Reason != "fit" || yearsVisibility(got) != matching.Years {
		t.Errorf("want hidden for 3 model years only, got %+v", match)
	}
}

func TestShouldKeepHigherAIYearsWhenAdRequiresLess(t *testing.T) {
	t.Parallel()
	demand := "Du må ha minst 3 års erfaring"
	answer := requireYearsAnswer(t, modelYears(7)...)
	candidate, limits := yearsCandidate(), yearsLimits("0-1")

	higher, ok := matching.Classify(answer, "Developer", &demand, candidate, limits, yearsVersion)

	if !ok {
		t.Fatal("classification rejected")
	}
	checkDemand(t, higher, 7, 3, "minst 3 års erfaring")
}

func TestShouldPutExperienceBlockerFirst(t *testing.T) {
	t.Parallel()
	answer := requireYearsAnswer(t, `"blockers": []`, `"blockers": ["a","Candidate does not have 3 years of experience","b","c","d"]`)
	text := "Du må ha minst 3 års erfaring"
	candidate, limits := yearsCandidate(), yearsLimits("0-1")

	got, ok := matching.Classify(answer, "Developer", &text, candidate, limits, yearsVersion)

	if !ok {
		t.Fatal("classification rejected")
	}
	checkDemand(t, got, 3, 3, "minst 3 års erfaring", "a", "b", "c", "d")
}

func TestShouldScanLongDescriptions(t *testing.T) {
	t.Parallel()
	const size = 1 << 20
	const phrase = "Minst 3 års erfaring"
	for _, tc := range []struct {
		name, part string
		repeats    int
	}{
		{"should find demand across separate items", phrase + ". ", 10000},
		{"should find demand in one long item", phrase + " ", 10000},
		{"should ignore repeated mentor offers", "Du får en fadder med minst 3 års erfaring ", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := strings.Repeat(tc.part, tc.repeats)
			if tc.repeats == 0 {
				text = strings.Repeat(tc.part, size/len(tc.part)+1)[:size]
			}
			text += strings.Repeat(" ", size-len(text))
			answer := requireYearsAnswer(t)
			candidate, limits := yearsCandidate(), yearsLimits("0-1")

			start := time.Now()
			got, ok := matching.Classify(answer, "Developer", &text, candidate, limits, yearsVersion)

			t.Logf("Classify %d bytes: %v", len(text), time.Since(start))
			if !ok {
				t.Fatal("long description rejected")
			}
			if tc.repeats == 0 {
				checkNoDemand(t, got)
				return
			}
			checkDemand(t, got, 3, 3, phrase)
		})
	}
}

func companyAds() []yearAd {
	return []yearAd{
		{"should keep minimum for products we help build", "We need a developer with at least 5 years of experience and a passion for the products we help build", 5, "at least 5 years of experience"},
		{"should keep minimum before a job offer", "Er du utvikler med minst 3 års erfaring kan vi tilby deg en spennende jobb", 3, "minst 3 års erfaring"},
		{"should keep minimum before a pay offer", "Developer with at least 5 years of experience, we offer great pay", 5, "at least 5 years of experience"},
		{"should keep minimum before team activities", "We are looking for someone with 3+ years of experience to join a team where we have fun", 3, "3+ years of experience"},
		{"should ignore employer experience at the start", "Med 10+ års erfaring er vi en trygg arbeidsgiver", 0, ""},
		{"should ignore company experience after a dash", "- With 10+ years of experience we are a leading company", 0, ""},
		{"should ignore years the company has", "Vi har 10+ års erfaring", 0, ""},
	}
}

func juniorAds() []yearAd {
	return []yearAd{
		{"should keep minimum for encouraging juniors", "Minst 5 års erfaring, og du oppfordrer juniorer til å utvikle seg", 5, "Minst 5 års erfaring"},
		{"should keep minimum for helping juniors", "Minst 5 års erfaring, og du hjelper juniorer med å søke råd", 5, "Minst 5 års erfaring"},
		{"should keep minimum for a passive invitation", "Minst 5 års erfaring, men juniorer oppfordres til å søke", 5, "Minst 5 års erfaring"},
		{"should keep minimum when a junior can apply", "Minst 5 års erfaring, men er du junior kan du også søke", 5, "Minst 5 års erfaring"},
		{"should keep minimum when you encourage juniors", "Minst 5 års erfaring, we expect you encourage juniors", 5, "Minst 5 års erfaring"},
		{"should keep minimum for a negated invitation", "Minst 5 års erfaring, men vi ønsker ikke juniorer velkommen", 5, "Minst 5 års erfaring"},
		{"should keep minimum for mentoring junior developers", "At least 5 years of experience, and you encourage junior developers to grow", 5, "At least 5 years of experience"},
		{"should keep minimum for a passive english invitation", "At least 5 years of experience, but juniors are welcome to apply", 5, "At least 5 years of experience"},
		{"should waive minimum with inverted word order", "Minst 5 års erfaring, da vurderer vi også juniorer", 0, ""},
		{"should waive minimum when we welcome juniors", "Minst 5 års erfaring, but we also welcome juniors", 0, ""},
		{"should waive minimum for an explicit norwegian welcome", "Minst 5 års erfaring, men vi ønsker også juniorer velkommen", 0, ""},
	}
}

func waiverAds() []yearAd {
	return []yearAd{
		{"should keep minimum before a joined licence", "Minst 5 års erfaring og førerkort, men det er ikke et krav", 5, "Minst 5 års erfaring"},
		{"should keep minimum before joined skills", "Minst 5 års erfaring med Java og Kotlin, men dette er ikke et krav", 5, "Minst 5 års erfaring"},
		{"should keep minimum before joined English skills", "At least 5 years of experience with Java and Kotlin, but this is not a requirement", 5, "At least 5 years of experience"},
		{"should keep minimum before joined skills with a parenthetical waiver", "Minst 5 års erfaring med Java og Kotlin (men dette er ikke et krav)", 5, "Minst 5 års erfaring"},
		{"should keep minimum before joined skills with a following waiver", "Minst 5 års erfaring med Java og Kotlin. Men dette er ikke et krav", 5, "Minst 5 års erfaring"},
		{"should waive minimum with joined adjectives", "Minst 5 års relevant og variert erfaring, men dette er ikke et krav", 0, ""},
		{"should waive minimum before joined training offer", "Minst 5 års erfaring, men dette er ikke et krav og vi lærer deg opp", 0, ""},
		{"should waive minimum after a joined licence", "Førerkort og minst 5 års erfaring, men dette er ikke et krav", 0, ""},
		{"should waive minimum with Android", "Minst 5 års erfaring med Android, men dette er ikke et krav", 0, ""},
		{"should keep minimum before an AWS waiver", "Minst 5 års erfaring, og AWS er et pluss, men det er ikke et krav", 5, "Minst 5 års erfaring"},
		{"should keep minimum before a SQL waiver", "Minst 5 års erfaring med Java og kunnskap om SQL, men dette er ikke et krav", 5, "Minst 5 års erfaring"},
		{"should waive minimum with a Java preference", "Minst 5 års erfaring, helst med Java, men dette er ikke et krav", 0, ""},
	}
}

func sentenceAds() []yearAd {
	return []yearAd{
		{"should waive minimum in parentheses", "Minst 3 års erfaring (men dette er ikke et krav)", 0, ""},
		{"should waive minimum after a dash", "Minst 3 års erfaring – men dette er ikke et krav", 0, ""},
		{"should waive minimum after a hyphen", "Minst 3 års erfaring - men dette er ikke et krav", 0, ""},
		{"should waive minimum without punctuation", "Minst 3 års erfaring men dette er ikke et krav", 0, ""},
		{"should waive minimum in the next sentence", "Minst 3 års erfaring. Men dette er ikke et krav", 0, ""},
		{"should waive minimum in the next english sentence", "At least 3 years of experience. But this is not a requirement", 0, ""},
		{"should keep minimum across an intervening sentence", "Minst 3 års erfaring. Førerkort er en fordel. Men dette er ikke et krav", 3, "Minst 3 års erfaring"},
		{"should keep minimum before a separate SQL waiver", "Minst 3 års erfaring med Java og kunnskap om SQL. Men dette er ikke et krav", 3, "Minst 3 års erfaring"},
		{"should keep minimum across a line break", "Minst 3 års erfaring.\nMen dette er ikke et krav", 3, "Minst 3 års erfaring"},
		{"should keep minimum without a contrasting conjunction", "Minst 3 års erfaring. Dette er ikke et krav", 3, "Minst 3 års erfaring"},
	}
}
