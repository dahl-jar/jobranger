package webrequests

import (
	"net/http"
	"strings"
	"time"
)

const maxDelay = 300 * time.Second

func retryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}

	if delay, ok := retrySeconds(value); ok {
		return delay, true
	}

	date, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}

	return min(max(date.Sub(now), 0), maxDelay), true
}

func retrySeconds(value string) (time.Duration, bool) {
	const maxSeconds = int64(maxDelay / time.Second)

	var seconds int64
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return 0, false
		}

		seconds = min(maxSeconds, seconds*10+int64(digit-'0'))
	}

	return time.Duration(seconds) * time.Second, true
}
