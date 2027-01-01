package jobsourcestests

import (
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
)

var teamtailorFeed = config.Feed{Kind: "teamtailor", Key: "one", Company: "Acme", Board: "https://example.test/rss"}

const (
	teamtailorPlace = "<location><country>Norway</country><city>Oslo</city></location>"
	teamtailorItem  = "<item><guid>1</guid><title>Cook</title><link>u</link>" + teamtailorPlace + "</item>"
	teamtailorRSS   = "<rss><channel>" + teamtailorItem + "</channel></rss>"
)

func TestShouldListNorwegianFeedItems(t *testing.T) {
	t.Parallel()
	source, input, _ := readEmployer(t, teamtailorFeed, sourceFixture(t, "teamtailor_jobs.xml"))

	outcome := jobsources.Read(t.Context(), source, input)

	listing := feedListings(t, outcome, 1)[0]
	feedAd(t, listing, "teamtailor:one", "100", "Graduate Developer", "https://careers.example.test/jobs/100-graduate-developer", "Oslo", "Build Java services.", "2026-08-24T06:15:00+00:00")
}

func TestShouldUseFirstChannel(t *testing.T) {
	t.Parallel()
	second := strings.Replace(teamtailorItem, "1", "2", 1)
	body := strings.Replace(teamtailorRSS, "</rss>", "<channel>"+second+"</channel></rss>", 1)
	source, input, _ := readEmployer(t, teamtailorFeed, []byte(body))

	outcome := jobsources.Read(t.Context(), source, input)

	listing := feedListings(t, outcome, 1)[0]
	feedAd(t, listing, "teamtailor:one", "1", "Cook", "u", "Oslo", "", "")
}

func TestShouldKeepLocationOrder(t *testing.T) {
	t.Parallel()
	nested := "<location><country>Norge</country><name>Bergen</name></location>"
	places := strings.Replace(teamtailorPlace, "<city>", nested+"<city>", 1) + teamtailorPlace + "<location><country>Norway</country></location>"
	source, input, _ := readEmployer(t, teamtailorFeed, []byte(strings.Replace(teamtailorRSS, teamtailorPlace, places, 1)))

	outcome := jobsources.Read(t.Context(), source, input)

	listing := feedListings(t, outcome, 1)[0]
	feedAd(t, listing, "teamtailor:one", "1", "Cook", "u", "Oslo, Bergen", "", "")
}

func TestShouldWarnAboutIncompleteFeedItems(t *testing.T) {
	t.Parallel()
	foreign := strings.Replace(teamtailorItem, "Norway", "Sweden", 1)
	items := strings.Replace(foreign, "<guid>1</guid>", "", 1) + strings.Replace(teamtailorItem, "Cook", " ", 1) + strings.Replace(teamtailorItem, "<link>u</link>", "", 1) + foreign
	source, input, logText := readEmployer(t, teamtailorFeed, []byte(strings.Replace(teamtailorRSS, teamtailorItem, items, 1)))

	outcome := jobsources.Read(t.Context(), source, input)

	feedListings(t, outcome, 0)
	wantSkippedWarning(t, logText(), "teamtailor.item.skipped", "teamtailor:one", 3)
}

func TestShouldReadFeedEncodings(t *testing.T) {
	t.Parallel()
	const latin = `<?xml version="1.0" encoding="ISO-8859-1"?>`
	for _, tc := range []struct{ name, prefix, title, want string }{
		{"should drop the BOM", "\ufeff", "ø", "ø"},
		{"should convert Latin-1 once", latin, "\xf8", "ø"},
		{"should respect declared Latin-1", latin, "ø", "Ã¸"},
		{"should convert the whole body", "", "ø\xff", "Ã¸ÿ"},
		{"should reject repeated declarations in UTF-8", latin + latin, "ø", ""},
		{"should reject repeated declarations in Latin-1", latin + latin, "\xf8", ""},
		{"should reject windows-1252", strings.Replace(latin, "ISO-8859-1", "windows-1252", 1), "Cook", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := tc.prefix + strings.Replace(teamtailorRSS, "Cook", tc.title, 1)
			source, input, logText := readEmployer(t, teamtailorFeed, []byte(body))

			outcome := jobsources.Read(t.Context(), source, input)

			if tc.want == "" {
				feedRejected(t, outcome, logText(), "teamtailor:one", "teamtailor returned malformed XML")
				return
			}
			listing := feedListings(t, outcome, 1)[0]
			feedAd(t, listing, "teamtailor:one", "1", tc.want, "u", "Oslo", "", "")
		})
	}
}

func TestShouldRejectBrokenFeeds(t *testing.T) {
	t.Parallel()
	const malformed = "teamtailor returned malformed XML"
	const missing = "teamtailor feed has no RSS channel"
	for _, tc := range []struct{ name, body, reason string }{
		{"should reject empty input", "", malformed},
		{"should reject HTML", "<html/>", missing},
		{"should require a channel", "<rss/>", missing},
		{"should reject mismatched tags", strings.Replace(teamtailorRSS, "</item>", "</bad>", 1), malformed},
		{"should reject unknown entities", strings.Replace(teamtailorRSS, "Cook", "&bad;", 1), malformed},
		{"should inspect the tail", strings.Replace(teamtailorRSS, "</rss>", "<extra>", 1), malformed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			source, input, logText := readEmployer(t, teamtailorFeed, []byte(tc.body))

			outcome := jobsources.Read(t.Context(), source, input)

			feedRejected(t, outcome, logText(), "teamtailor:one", tc.reason)
		})
	}
}

func TestShouldLimitEveryFeedNode(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, child string }{
		{"should allow depth 32", ""}, {"should limit elements", "<x/>"}, {"should limit text", " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tail := strings.Repeat("<x>", 32) + tc.child + strings.Repeat("</x>", 32)
			source, input, logText := readEmployer(t, teamtailorFeed, []byte(strings.Replace(teamtailorRSS, "</rss>", tail+"</rss>", 1)))

			outcome := jobsources.Read(t.Context(), source, input)

			if tc.child != "" {
				feedRejected(t, outcome, logText(), "teamtailor:one", "teamtailor feed nests deeper than 32 levels")
				return
			}
			listing := feedListings(t, outcome, 1)[0]
			feedAd(t, listing, "teamtailor:one", "1", "Cook", "u", "Oslo", "", "")
		})
	}
}

func TestShouldReadMailDates(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, date, want string }{
		{"should convert the offset to UTC", "Mon, 24 Aug 2026 08:15:00 +0200", "2026-08-24T06:15:00+00:00"},
		{"should omit an impossible day", "Tue, 31 Feb 2026 08:15:00 +0200", ""},
		{"should omit invalid text", "bad", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := strings.Replace(teamtailorRSS, "</item>", "<pubDate>"+tc.date+"</pubDate></item>", 1)
			source, input, _ := readEmployer(t, teamtailorFeed, []byte(body))

			outcome := jobsources.Read(t.Context(), source, input)

			listing := feedListings(t, outcome, 1)[0]
			feedAd(t, listing, "teamtailor:one", "1", "Cook", "u", "Oslo", "", tc.want)
		})
	}
}
