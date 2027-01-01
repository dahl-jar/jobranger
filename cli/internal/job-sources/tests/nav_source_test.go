package jobsourcestests

import (
	"maps"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
)

func TestShouldStartThirtyDaysBack(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		nurse := strings.Replace(navItem(navB), "Utvikler", "Nurse", 1)
		site := navSetup(t, navPage(navFirst, navSecond, navItem(navA), nurse))
		site.bodies[navSecond] = navPage(navSecond, "", nurse, navItem(navC))

		outcome := site.read(t)

		site.wantPaths(t, navRoot, navSecond, navEntry+navA, navEntry+navC)
		navPlaces(t, navBatch(t, outcome, navA, navC), navSecond, navC+navFirstTime, "{}")
		if log := site.logText(t); log != "" {
			t.Errorf("unexpected NAV log: %s", log)
		}
	})
}

func TestShouldRecoverMissingPage(t *testing.T) {
	t.Parallel()
	baker := func(id string) string { return strings.Replace(navItem(id), "Utvikler", "Baker", 1) }
	for position, paths := range map[string][]string{
		navFirst:                       {navFirst, navRoot, navEntry + navB, navEntry + navA},
		"https://other.example.test/p": {navRoot, navEntry + navB, navEntry + navA},
	} {
		site := navSetup(t, navPage(navSecond, "", baker(navB), baker(navC), navItem(navA)))
		site.input.Places = map[string]string{"nav_position": position, "nav_marker": navA + navFirstTime}
		site.input.KnownIDs["nav:"+navB] = true
		site.statuses[navFirst] = 404
		batch := navBatch(t, site.read(t), navA)
		site.wantPaths(t, paths...)
		navPlaces(t, batch, navSecond, navA+navFirstTime, "{}")
		if len(batch.Updated) != 1 || batch.Updated[0].ID != "nav:"+navB {
			t.Error(batch.Updated)
		}
	}
}

func TestShouldFailMissingRoot(t *testing.T) {
	t.Parallel()
	site := navSetup(t, "")
	site.statuses[navRoot] = 404

	outcome := site.read(t)

	site.wantPaths(t, navRoot)
	navFailure(t, outcome, "nav feed failed")
}

func TestShouldRejectMissingToken(t *testing.T) {
	t.Parallel()
	site := navSetup(t, "")
	site.bodies[navTokenPath] = "none"

	outcome := site.read(t)

	site.wantPaths(t)
	navFailure(t, outcome, "nav token failed")
	site.wantEvent(t, "nav.token.failed", "invalid_response")
}

func TestShouldReportUnavailableToken(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		site := navSetup(t, "")
		site.statuses[navTokenPath] = 503

		outcome := site.read(t)

		site.wantPaths(t, navTokenPath, navTokenPath)
		navFailure(t, outcome, "nav token failed")
		site.wantEvent(t, "nav.token.failed", "http_status", `"status":503`)
	})
}

func TestShouldOpenFinalActiveAdsOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		site := navSetup(t, navPage(navFirst, navSecond, navItem(navA), navItem(navB), navItem(navC)))
		site.bodies[navSecond] = navPage(navSecond, "", navItem(navC), navEdit(navA), strings.Replace(navEdit(navB), "ACTIVE", "INACTIVE", 1))
		site.input.Places[navFailures] = `{"nav:` + navB + `":` + navOld + `}`

		outcome := site.read(t)

		site.wantPaths(t, navRoot, navSecond, navEntry+navC, navEntry+navA)
		batch := navBatch(t, outcome, navC, navA)
		flags := map[string]bool{"nav:" + navA: true, "nav:" + navB: true, "nav:" + navC: true}
		if !maps.Equal(batch.SeenIDs, flags) {
			t.Error(batch.SeenIDs)
		}
		flags["nav:"+navB] = false
		if !maps.Equal(batch.Active, flags) {
			t.Error(batch.Active)
		}
		navPlaces(t, batch, navSecond, navB+navSecondTime, "{}")
	})
}

func TestShouldReadNewChangesOnly(t *testing.T) {
	t.Parallel()
	edit := strings.Replace(navEdit(navA), "Utvikler", "Nurse", 1)
	site := navSetup(t, "")
	site.input.Places = map[string]string{"nav_position": navFirst, "nav_marker": navA + navFirstTime}
	site.bodies[navFirst] = navPage(navFirst, "", navItem(navB), navItem(navA), edit)
	site.bodies[navEntry+navA] = `{"ad_content":{"title":"Nurse","jobtitle":"Utvikler"}}`

	outcome := site.read(t)

	site.wantPaths(t, navFirst, navEntry+navA)
	navPlaces(t, navBatch(t, outcome, navA), navFirst, navA+navSecondTime, "{}")
}

func TestShouldSkipRepeatedBoundary(t *testing.T) {
	t.Parallel()
	site := navSetup(t, "")
	site.input.Places = map[string]string{"nav_position": navFirst, "nav_marker": navA + navSecondTime}
	site.bodies[navFirst] = navPage(navFirst, navSecond, navItem(navB), navItem(navA), navEdit(navA))
	site.bodies[navSecond] = navPage(navSecond, "", navEdit(navA), navItem(navC))

	outcome := site.read(t)

	site.wantPaths(t, navFirst, navSecond, navEntry+navC)
	navPlaces(t, navBatch(t, outcome, navC), navSecond, navC+navFirstTime, "{}")
}

func TestShouldReplayChangedPage(t *testing.T) {
	t.Parallel()
	site := navSetup(t, "")
	site.input.Places = map[string]string{"nav_position": navSecond, "nav_marker": navA + navFirstTime}
	site.bodies[navSecond] = navPage(navSecond, "", navItem(navB), navItem(navC))

	outcome := site.read(t)

	site.wantPaths(t, navSecond, navEntry+navB, navEntry+navC)
	navPlaces(t, navBatch(t, outcome, navB, navC), navSecond, navC+navFirstTime, "{}")
}

func TestShouldRestartInterruptedScan(t *testing.T) {
	t.Parallel()
	for _, stop := range []string{navTokenPath, navSecond} {
		site := navSetup(t, navPage(navFirst, navSecond, navItem(navA)))
		site.stop = stop

		outcome := site.read(t)

		batch := navBatch(t, outcome)
		if !outcome.Cancelled || len(batch.Places)+len(batch.Active)+len(batch.SeenIDs) != 0 {
			t.Errorf("interrupted scan %+v", batch)
		}
	}
}

func TestShouldSaveInterruptedDetails(t *testing.T) {
	t.Parallel()
	site := navSetup(t, navPage(navFirst, "", navItem(navA), navItem(navB), navItem(navC)))
	site.stop = navEntry + navB

	outcome := site.read(t)

	site.wantPaths(t, navRoot, navEntry+navA, navEntry+navB)
	batch := navBatch(t, outcome, navA)
	if !outcome.Cancelled || len(batch.SeenIDs) != 3 || len(batch.Active) != 3 {
		t.Errorf("partial batch %+v", batch)
	}
	navPlaces(t, batch, navFirst, navC+navFirstTime, `{"nav:`+navB+`":`+navNew+`,"nav:`+navC+`":`+navNew+`}`)
}

func TestShouldResumeInterruptedDetails(t *testing.T) {
	t.Parallel()
	site := navSetup(t, "")
	site.input.Places = map[string]string{"nav_position": navFirst, "nav_marker": navC + navFirstTime, navFailures: `{"nav:` + navB + `":` + navNew + `,"nav:` + navC + `":` + navNew + `}`}
	site.bodies[navFirst] = navPage(navFirst, "", navItem(navA), navItem(navB), navItem(navC))

	outcome := site.read(t)

	site.wantPaths(t, navFirst, navEntry+navB, navEntry+navC)
	batch := navBatch(t, outcome, navB, navC)
	if len(batch.SeenIDs) != 0 {
		t.Error(batch.SeenIDs)
	}
	navPlaces(t, batch, navFirst, navC+navFirstTime, "{}")
}

func TestShouldKeepInterruptedRetryTime(t *testing.T) {
	t.Parallel()
	site := navSetup(t, navPage(navFirst, ""))
	site.stop = navEntry + navA
	site.input.Places[navFailures] = `{"nav:` + navA + `":` + navOld + `}`

	outcome := site.read(t)

	if !outcome.Cancelled {
		t.Error("retry did not stop")
	}
	navPlaces(t, navBatch(t, outcome), navFirst, "", `{"nav:`+navA+`":`+navOld+`}`)
}

func TestShouldStopAtPageLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		site := navSetup(t, "")
		path := navRoot
		var paths []string
		for number := 1; number <= 200; number++ {
			paths = append(paths, path)
			next := navRoot + "/" + strconv.Itoa(number+1)
			site.bodies[path] = navPage("", next)
			path = next
		}
		site.bodies[navRoot+"/200"] = navPage("", path, navItem(navA))
		site.bodies[path] = navPage("", "", navItem(navA), navItem(navB))

		outcome := site.read(t)

		site.wantPaths(t, append(paths, navEntry+navA)...)
		navPlaces(t, navBatch(t, outcome, navA), navRoot+"/200", navA+navFirstTime, "{}")
	})
}

func TestShouldOrderSavedFailures(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		site := navSetup(t, "")
		site.input.Places = map[string]string{"nav_position": navFirst, navFailures: `{"nav:` + navC + `":` + navOld + `,"nav:` + navA + `":` + navOld + `,"nav:` + navB + `":` + navOld + `}`}
		site.bodies[navFirst] = navPage("", "", navEdit(navB))
		site.statuses[navEntry+navB] = 503
		site.bodies[navEntry+navC] = navNurse

		outcome := site.read(t)

		site.wantPaths(t, navFirst, navEntry+navB, navEntry+navB, navEntry+navB, navEntry+navA, navEntry+navC)
		navPlaces(t, navBatch(t, outcome, navA), navFirst, navB+navSecondTime, `{"nav:`+navB+`":`+navOld+`}`)
		site.wantEvent(t, "nav.entry.failed", "http_status", `"status":503`, "nav:"+navB)
	})
}

func TestShouldRetainUnreadableAds(t *testing.T) {
	t.Parallel()
	for _, body := range []string{"{", "[]"} {
		site := navSetup(t, navPage(navFirst, "", navItem(navA), navItem(navB)))
		site.bodies[navEntry+navA] = body

		outcome := site.read(t)

		navPlaces(t, navBatch(t, outcome, navB), navFirst, navB+navFirstTime, `{"nav:`+navA+`":`+navNew+`}`)
		site.wantEvent(t, "nav.entry.failed", "invalid_response", "nav:"+navA)
	}
}

func TestShouldCloseMaskedAd(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		active     bool
	}{
		{"should close masked ad", `{"status":"INACTIVE"}`, false},
		{"should ignore closed content", `{"status":"INACTIVE","ad_content":{}}`, false},
		{"should keep active flag", "{}", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			site := navSetup(t, navPage(navFirst, "", navItem(navA)))
			site.input.KnownIDs["nav:"+navA] = true
			site.bodies[navEntry+navA] = tc.body

			outcome := site.read(t)

			batch := navBatch(t, outcome)
			if len(batch.Updated) != 0 || !maps.Equal(batch.Active, map[string]bool{"nav:" + navA: tc.active}) {
				t.Error(batch)
			}
		})
	}
}

func TestShouldRejectBrokenFeed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"encoding", "\xff", 0},
		{"json", "{", 0},
		{"array", "[]", 0},
		{"null items", `{"items":null}`, 0},
		{"numeric link", `{"feed_url":5}`, 0},
		{"foreign link", `{"next_url":"https://other.example.test"}`, 0},
		{"repeat", navPage("", navFirst), 0},
		{"unauthorized", "", 401},
	} {
		t.Run("should reject "+tc.name, func(t *testing.T) {
			t.Parallel()
			site := navSetup(t, "")
			site.input.Places["nav_position"] = navFirst
			site.bodies[navFirst] = navPage("", navSecond, navItem(navA))
			site.bodies[navSecond] = tc.body
			site.statuses[navSecond] = tc.status

			outcome := site.read(t)

			site.wantPaths(t, navFirst, navSecond)
			navFailure(t, outcome, "nav feed failed")
			if tc.status == 401 {
				site.wantEvent(t, "nav.feed.failed", "http_status", `"status":401`)
			} else {
				site.wantEvent(t, "nav.feed.failed", "invalid_response", `"reason":"`)
			}
		})
	}
}

func TestShouldCountInvalidEntries(t *testing.T) {
	t.Parallel()
	missing := strings.Replace(navItem(navA), `"status":"ACTIVE",`, "", 1)
	site := navSetup(t, navPage(navFirst, "", "null", "{}", navItem(strings.ReplaceAll(navA, "-", "")), missing))

	outcome := site.read(t)

	batch := navBatch(t, outcome)
	if !maps.Equal(batch.Active, map[string]bool{"nav:" + navA: false}) {
		t.Error(batch.Active)
	}
	site.wantEvent(t, "nav.feed.skipped", `"skipped":3`)
}

func TestShouldReadDeveloperFields(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, field string
		ids         []string
	}{
		{"category", `"occupationCategories":[{"level1":"it","level2":"utvikling"}]`, []string{navA}},
		{"prefix", `"categoryList":[{"categoryType":"STYRK08","code":"25120"}]`, []string{navA}},
		{"job title", `"jobtitle":"Utvikler"`, []string{navA}},
		{"title", `"title":"Utvikler"`, []string{navA}},
		{"numeric code", `"categoryList":[{"categoryType":"STYRK08","code":25120}]`, nil},
	} {
		t.Run("should filter by "+tc.name, func(t *testing.T) {
			t.Parallel()
			site := navSetup(t, "")
			site.input.Places["nav_position"] = navFirst
			site.bodies[navFirst] = navPage("", "", strings.Replace(navItem(navA), "Utvikler", "Nurse", 1))
			site.bodies[navEntry+navA] = `{"ad_content":{` + tc.field + `}}`

			outcome := site.read(t)

			site.wantPaths(t, navFirst, navEntry+navA)
			navBatch(t, outcome, tc.ids...)
		})
	}
}

func TestShouldReadNAVFixture(t *testing.T) {
	t.Parallel()
	site := navSetup(t, navPage(navFirst, "", navItem(navA)))
	site.bodies[navEntry+navA] = strings.Replace(navFixture(t), "Barne- og ungdomsarbeider, 80 % vikariat", "Utvikler", 1)

	outcome := site.read(t)

	batch := navBatch(t, outcome, navA)
	ad := batch.Ads[0]
	const description = "Vil du jobbe med barn og unge? Teamet bygger og drifter interne verktøy for planlegging og rapportering. Du jobber tett med produkteier og andre utviklere, tar oppgaver fra idé til produksjon og får ansvar for egne leveranser fra første dag. Vi bruker kodegjennomgang, parprogrammering og automatiske tester, og vi deployer flere ganger i uken. Ny teknologi tas inn når teamet ser at den løser et konkret problem."
	wantText(t, "ad.ApplyURL", ad.ApplyURL, "https://jobs.example.com/apply/1001?channel=NavRest&iso=no")
	wantText(t, "ad.Description", ad.Description, description)
	wantText(t, "ad.Published", ad.Published, "2026-08-23T22:00:00+00:00")
	wantText(t, "ad.Deadline", ad.Deadline, "2026-09-07")
	if ad.Title != "Utvikler" || ad.Company != "Org One kommune" || ad.Location != "BERGEN" || ad.URL != "https://arbeidsplassen.nav.no/stillinger/stilling/"+navA {
		t.Errorf("mapped ad %+v", ad)
	}
}

func TestShouldMapChangedAd(t *testing.T) {
	t.Parallel()
	site := navSetup(t, "")
	site.input.Places["nav_position"] = navFirst
	site.input.KnownIDs["nav:"+navA] = true
	site.bodies[navFirst] = navPage("", "", strings.Replace(navItem(navA), "Utvikler", "Nurse", 1))
	site.bodies[navEntry+navA] = `{"ad_content":{"title":"Nurse","workLocations":[{"city":" Oslo ","municipal":"OSLO"},{"city":"Bergen"}],"link":"","sourceurl":"u","published":"2026-10-20","expires":"short"}}`

	outcome := site.read(t)

	batch := navBatch(t, outcome)
	if len(batch.Updated) != 1 {
		t.Fatal(batch.Updated)
	}
	ad := batch.Updated[0]
	wantText(t, "ad.Published", ad.Published, "2026-10-20")
	if ad.ID != "nav:"+navA || ad.Title != "Nurse" || ad.Location != "Oslo, Bergen" || ad.URL != "u" || ad.Deadline != nil {
		t.Error(ad)
	}
}
