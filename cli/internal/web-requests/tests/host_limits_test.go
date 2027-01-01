package webrequeststests

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

func TestShouldSpaceConcurrentStarts(t *testing.T) {
	t.Parallel()
	for host, starts := range map[string][]float64{
		"www.finn.no":              {0, 2, 4, 6, 8, 10},
		"www.linkedin.com":         {0, 3, 6, 9, 12, 15},
		"pam-stilling-feed.nav.no": {0, 0, 0, 0, .5, 1},
		"finn.no":                  {0, 0, 1, 2, 3, 4},
	} {
		timedCase(t, "should space "+host, func(t *testing.T, history *visits) {
			t.Helper()
			release := make(chan struct{})
			client := history.client(func(int, *http.Request) (*http.Response, error) { <-release; return answer(200, "ok"), nil })
			var results []<-chan error

			for range starts {
				results = append(results, start(t.Context(), client, "https://"+host))
			}
			time.Sleep(16 * time.Second)
			close(release)

			for _, result := range results {
				requireAll(t, <-result)
			}
			slices.Sort(history.starts)
			history.check(t, starts...)
		})
	}
}

func TestShouldShareStartsAcrossPorts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var history visits
		client := history.client(success)
		otherClient := history.client(success)

		secure := <-start(t.Context(), client, "https://A.test")
		plain := <-start(t.Context(), client, "http://a.test:81")
		queued := start(t.Context(), client, firstURL)
		synctest.Wait()
		otherHost := <-start(t.Context(), client, secondURL)
		otherClientResult := <-start(t.Context(), otherClient, firstURL)
		queuedError := <-queued

		requireAll(t, secure, plain, otherHost, otherClientResult, queuedError)
		history.check(t, 0, 0, 0, 0, 1)
		if history.requests[4].URL.String() != firstURL {
			t.Fatal("wrong host queued")
		}
	})
}

func TestShouldKeepReservedStarts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var history visits
		release := make(chan struct{})
		client := history.recoverAfter(func() (*http.Response, error) {
			<-release
			return answer(429, ""), nil
		})

		first := start(t.Context(), client, firstURL)
		synctest.Wait()
		secondResult := <-start(t.Context(), client, firstURL)
		ctx, cancel := context.WithCancel(t.Context())
		cancelled := start(ctx, client, firstURL)
		synctest.Wait()
		survivor := start(t.Context(), client, firstURL)
		time.Sleep(100 * time.Millisecond)
		cancel()
		cancelError := <-cancelled
		time.Sleep(100 * time.Millisecond)
		close(release)
		firstError := <-first
		time.Sleep(100 * time.Millisecond)
		laterResult := <-start(t.Context(), client, firstURL)
		survivorError := <-survivor

		if !errors.Is(cancelError, context.Canceled) {
			t.Fatalf("cancel: %v", cancelError)
		}
		requireAll(t, secondResult, firstError, laterResult, survivorError)
		history.check(t, 0, 0, 2, 30.2)
	})
}

func TestShouldKeepLaterPenalty(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var history visits
		client := history.client(func(index int, _ *http.Request) (*http.Response, error) {
			switch index {
			case 0:
				time.Sleep(time.Second)
				return answer(500, ""), nil
			case 1:
				return delayed(503, "60"), nil
			}
			return answer(200, "ok"), nil
		})

		slow := start(t.Context(), client, firstURL)
		synctest.Wait()
		penaltyResult := <-start(t.Context(), client, firstURL)
		slowError := <-slow
		firstRetry := <-start(t.Context(), client, firstURL)
		secondRetry := <-start(t.Context(), client, firstURL)

		requireAll(t, penaltyResult, slowError, firstRetry, secondRetry)
		history.check(t, 0, 0, 60, 61)
	})
}

func TestShouldLeaveBusyHostUnreserved(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var history visits
		client := history.afterDelay(503, "120")
		busyResult := <-start(t.Context(), client, firstURL)
		requireAll(t, busyResult)
		before := time.Now()

		response, err := client.Get(t.Context(), webrequests.Request{URL: firstURL, MaxWait: 10 * time.Second})

		if !errors.Is(err, webrequests.ErrHostBusy) || errors.Unwrap(err) == nil || time.Since(before) != 0 {
			t.Fatalf("busy after %s: %v", time.Since(before), err)
		}
		requireEmpty(t, response)
		history.check(t, 0)

		nextResult := <-start(t.Context(), client, firstURL)

		requireAll(t, nextResult)
		history.check(t, 0, 120)
	})
}
