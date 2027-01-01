package jobsourcestests

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
)

const (
	savedFields = `"title":"Software Engineer \u0026 Platform","company":"Org One AS","location":"Oslo, Oslo, Norway","published":"2026-10-08"`
	savedFirst  = `{"linkedin:42":{"since":"2027-01-08T00:00:00Z",` + savedFields + `}}`
	savedActive = "2027-01-08T00:00:00Z"
)

func (site *savedSite) savedAbandoned(t *testing.T, day string) []byte {
	t.Helper()
	lines, err := os.ReadFile(filepath.Join(site.directory, day+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var events []byte
	for line := range bytes.Lines(lines) {
		if bytes.Contains(line, []byte(`"source.page.abandoned"`)) {
			events = append(events, line...)
		}
	}
	return events
}

func TestShouldExpireEachFailure(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var site savedSite
		site.savedRun(t, "linkedin", 8, http.StatusServiceUnavailable, "42")
		site.savedRun(t, "linkedin", 9, http.StatusServiceUnavailable, "43")

		batch := site.savedRun(t, "linkedin", 15, http.StatusBadGateway)

		if batch.Places[linkedInFailures] != `{"linkedin:43":{"since":"2027-01-09T00:00:00Z",`+savedFields+`}}` {
			t.Fatal(batch.Places)
		}
		events := site.savedAbandoned(t, "2027-01-15")
		if bytes.Count(events, []byte("\n")) != 1 || !bytes.Contains(events, []byte(`"ad_id":"linkedin:42"`)) {
			t.Fatalf("events %s", events)
		}
	})
}

func TestShouldForgetRemovedAds(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusNotFound, http.StatusGone} {
		t.Run("should forget "+http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				site := failedNAV(t)

				batch := site.savedRun(t, "nav", 9, status)

				if batch.Places["nav_failed_ads"] != "{}" || len(site.savedAbandoned(t, "2027-01-09")) != 0 {
					t.Fatal(batch.Places)
				}

				again := site.savedRun(t, "nav", 10, http.StatusOK, "ACTIVE", "2027-01-10T00:00:00Z")

				if len(again.Ads) != 1 || again.Ads[0].ID != "nav:"+savedUUID {
					t.Fatal(again)
				}
			})
		})
	}
}

func TestShouldRecoverFromBrokenState(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"{", "null"} {
		t.Run("should replace "+state, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				site := savedSite{places: map[string]string{linkedInFailures: state}}

				batch := site.savedRun(t, "linkedin", 8, http.StatusServiceUnavailable, "42")

				if batch.Places[linkedInFailures] != savedFirst {
					t.Fatal(batch.Places)
				}
			})
		})
	}
}

func failedNAV(t *testing.T) *savedSite {
	t.Helper()
	site := new(savedSite)
	site.savedRun(t, "nav", 8, http.StatusServiceUnavailable, "ACTIVE", savedActive)
	return site
}
