package webrequeststests

import (
	"testing"

	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

func TestShouldLimitRetrySeconds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		values  []string
		seconds float64
	}{
		{"should read only the first line", []string{" 7 ", "99"}, 7},
		{"should wait 299 seconds", []string{"299"}, 299},
		{"should wait exactly five minutes", []string{"300"}, 300},
		{"should cap the wait at five minutes", []string{"301"}, 300},
		{"should cap an overflowing delay", []string{"999999999999999999999"}, 300},
		{"should default to thirty seconds without a delay", nil, 30},
		{"should ignore a signed delay", []string{"+8"}, 30},
	} {
		timedCase(t, tc.name, func(t *testing.T, history *visits) {
			t.Helper()
			client := history.afterDelay(429, tc.values...)

			_, err := client.Get(t.Context(), webrequests.Request{URL: firstURL})

			requireAll(t, err)
			history.check(t, 0, tc.seconds)
		})
	}
}

func TestShouldReadRetryDates(t *testing.T) {
	t.Parallel()
	for date, seconds := range map[string]float64{"Sat, 01 Jan 2000 00:00:05 GMT": 5, "Sat, 01 Jan 2000 00:06:00 GMT": 300} {
		timedCase(t, "should limit the wait until "+date, func(t *testing.T, history *visits) {
			t.Helper()
			client := history.afterDelay(503, date)

			_, err := client.Get(t.Context(), webrequests.Request{URL: firstURL})

			requireAll(t, err)
			history.check(t, 0, seconds)
		})
	}
}

func TestShouldRemoveBurstAfterZeroDelay(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"0", "Fri, 31 Dec 1999 23:59:59 GMT"} {
		timedCase(t, "should remove the burst after "+value, func(t *testing.T, history *visits) {
			t.Helper()
			client := history.afterDelay(429, value)

			for range 2 {
				_, err := client.Get(t.Context(), webrequests.Request{URL: "https://pam-stilling-feed.nav.no"})
				requireAll(t, err)
			}

			history.check(t, 0, 0, .5)
		})
	}
}
