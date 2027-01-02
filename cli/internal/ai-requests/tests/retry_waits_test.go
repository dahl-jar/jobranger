package airequeststests

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
)

type retryCase struct {
	name      string
	status    int
	header    http.Header
	retries   int
	anthropic bool
	date      time.Duration
	gap       time.Duration
}

func (tc retryCase) run(t *testing.T) {
	t.Helper()
	t.Run(tc.name, func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			limits := airequests.OpenAILimits()
			if tc.anthropic {
				limits = airequests.AnthropicLimits()
			}
			limits.Retries = tc.retries
			start := time.Now()
			if tc.date != 0 {
				tc.header.Set("Retry-After", " "+start.Add(tc.date).UTC().Format(http.TimeFormat)+" ")
			}
			var starts []time.Duration
			send := roundTrip(func(*http.Request) (*http.Response, error) {
				starts = append(starts, time.Since(start))
				if len(starts) == 1 {
					return response(tc.status, tc.header, strings.NewReader("")), nil
				}
				return response(200, nil, strings.NewReader("")), nil
			})
			client := airequests.NewClient(send, limits, zeroRandom)
			request := getRequest()
			want := []time.Duration{0}
			status := tc.status
			if tc.gap > 0 {
				want = append(want, tc.gap)
				status = 200
			}

			reply, err := client.Send(t.Context(), request)

			if err != nil || reply.Status != status || !slices.Equal(starts, want) {
				t.Errorf("status %d, starts %v, err %v; want %d, %v", reply.Status, starts, err, status, want)
			}
		})
	})
}

func TestShouldSpaceRepeatedFailures(t *testing.T) {
	t.Parallel()
	for _, status := range []int{408, 409, 429, 503, 500} {
		t.Run(fmt.Sprintf("should space %d failures", status), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				limits := airequests.OpenAILimits()
				random := zeroRandom
				want := []time.Duration{0, 500, 1500, 3500, 7500}
				if status == 500 {
					limits.Retries = 6
					random = func() float64 { return .5 }
					want = []time.Duration{0, 437500, 1312500, 3062500, 6562500, 13562500, 20562500}
				}
				var starts []time.Duration
				start := time.Now()
				send := roundTrip(func(*http.Request) (*http.Response, error) {
					starts = append(starts, time.Since(start))
					return response(status, nil, strings.NewReader("")), nil
				})
				client := airequests.NewClient(send, limits, random)
				request := getRequest()
				for i := range want {
					if status == 500 {
						want[i] *= time.Microsecond
					} else {
						want[i] *= time.Millisecond
					}
				}

				reply, err := client.Send(t.Context(), request)

				if err != nil || reply.Status != status || !slices.Equal(starts, want) {
					t.Errorf("status %d, starts %v, err %v; want %d, %v", reply.Status, starts, err, status, want)
				}
			})
		})
	}
}

func TestShouldHonorExactOverrides(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		status  int
		values  []string
		retries int
		gap     time.Duration
	}{
		{"should force retry", 400, []string{"true"}, 1, time.Second / 2},
		{"should reject uppercase", 400, []string{"TRUE"}, 1, 0},
		{"should reject padded choice", 400, []string{" true "}, 1, 0},
		{"should reject repeated choice", 400, []string{"true", "true"}, 1, 0},
		{"should stop on false", 503, []string{"false"}, 1, 0},
		{"should retry 300 on request", http.StatusMultipleChoices, []string{"true"}, 1, time.Second / 2},
		{"should keep success", 200, []string{"true"}, 1, 0},
		{"should stop at zero", 503, nil, 0, 0},
		{"should stop below zero", 503, nil, -1, 0},
		{"should ignore mixed case", 500, []string{"False"}, 1, time.Second / 2},
	} {
		retry := retryCase{name: tc.name, status: tc.status, header: http.Header{"X-Should-Retry": tc.values}, retries: tc.retries, gap: tc.gap}

		retry.run(t)
	}
}

func TestShouldPreferParsedMilliseconds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		values       []string
		milliseconds time.Duration
	}{
		{[]string{"250"}, 250}, {[]string{" +2.5e2 "}, 250}, {[]string{"0"}, 500}, {[]string{"-1"}, 500}, {[]string{"+NaN"}, 500}, {[]string{"1e-999"}, 500}, {[]string{"0x10"}, 12000}, {[]string{"1_0"}, 12000}, {[]string{"1", "2"}, 12000},
	} {
		retry := retryCase{name: fmt.Sprintf("should wait %d ms for %v", tc.milliseconds, tc.values), status: 429, header: http.Header{"Retry-After": {"12"}, "Retry-After-Ms": tc.values}, retries: 1, gap: tc.milliseconds * time.Millisecond}

		retry.run(t)
	}
}

func TestShouldLimitServerWaits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		seconds   string
		anthropic bool
		date      time.Duration
		gap       time.Duration
	}{
		{"2.5", false, 0, 2500},
		{"30", false, 0, 30000},
		{"60", false, 0, 60000},
		{"120", false, 0, 60000},
		{"", false, 12 * time.Second, 12000},
		{"", false, -24 * time.Hour, 500},
		{"121", false, 0, 0},
		{"1e999", false, 0, 0},
		{"+Infinity", false, 0, 500},
		{"+Inf", false, 0, 500},
		{"121", true, 0, 60000},
		{"1e999", true, 0, 60000},
		{"inf", true, 0, 60000},
		{"+Inf", true, 0, 60000},
	} {
		retry := retryCase{name: fmt.Sprintf("should wait %d ms for %s date %s anthropic %t", tc.gap, tc.seconds, tc.date, tc.anthropic), status: 429, header: http.Header{"Retry-After": {tc.seconds}, "X-Should-Retry": {"true"}}, retries: 1, anthropic: tc.anthropic, date: tc.date, gap: tc.gap * time.Millisecond}

		retry.run(t)
	}
}
