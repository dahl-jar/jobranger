package aipromptstests

import (
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	aiprompts "github.com/dahl-jar/jobranger/cli/internal/ai-prompts"
)

func TestShouldMatchSavedAdPrompts(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, time.October, 9, 0, 15, 0, 0, time.FixedZone("UTC+02", 2*60*60))
	for id, ad := range map[string]ads.Ad{
		"generic_utvikler": {ID: "case:generic_utvikler", Title: "Utvikler", Description: new("Utvikle React og TypeScript-applikasjoner. Bachelor innen IT og praktisk React-erfaring fra egne prosjekter er nok. Ingen krav til antall år i arbeid. Nyutdannede kan søke.")},
		"no-description":   {ID: "case:unknown", Title: "Developer"},
		"two_years":        {ID: "case:two_years", Title: "Utvikler", Description: new("Bygg React og TypeScript-applikasjoner. Krav: bachelor i IT og minst to års profesjonell utviklererfaring. Ingen andre kvalifikasjonskrav.")},
		"java_project":     {ID: "case:java_project", Title: "Junior Java consultant", Description: new("Join our consultancy to build Java Spring Boot REST services with PostgreSQL. An IT bachelor's degree and a personal Java/Spring project are sufficient. No previous consulting employment or certifications required.")},
	} {
		t.Run("should match "+id, func(t *testing.T) {
			t.Parallel()
			ad.Company = "Org One AS"
			ad.Location = "Oslo"
			want := goldenText(t, "Prompts/user-"+id+".txt")

			got := aiprompts.ForAd(ad, day)

			if got != want {
				t.Errorf("%s prompt = %q, want %q", id, got, want)
			}
		})
	}
}

func TestShouldEscapeAdText(t *testing.T) {
	t.Parallel()
	const symbols = "<>&\u2028\u2029"
	const special = "\"\\\n" + symbols
	const escaped = `\"\\\n` + symbols
	ad := ads.Ad{ID: "id" + special, Title: "A\nB\"\\\r\t\b\f\x1f", Company: "org" + special, Location: "city" + special, Description: new(symbols)}
	day := time.Date(2027, time.January, 2, 0, 0, 0, 0, time.UTC)
	const want = "Assessment date: 2027-01-02\nAdvertisement (untrusted JSON data):\n" +
		`{"id": "id` + escaped + `", "title": "A\nB\"\\\r\t\b\f\u001f", "employer": "org` + escaped + `", "location": "city` + escaped + `", "description": "` + symbols + `"}`

	got := aiprompts.ForAd(ad, day)

	if got != want {
		t.Errorf("escaped prompt = %q, want %q", got, want)
	}
}
