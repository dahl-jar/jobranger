package airequests

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	firstWait             = 500 * time.Millisecond
	longestBackoff        = 8 * time.Second
	jitterShare           = 0.25
	serverLimit           = 60 * time.Second
	millisecondsHeader    = "Retry-After-Ms"
	retryChoice           = "X-Should-Retry"
	millisecondsPerSecond = 1000
)

func retryNumber(text string) (float64, bool) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "inf", "+inf", "infinity", "+infinity":
		return math.Inf(1), true
	case "-inf", "-infinity":
		return math.Inf(-1), true
	case "nan", "+nan", "-nan":
		return math.NaN(), true
	}
	decimal := strings.Trim(text, " \t\n\r\v\f")
	for _, character := range decimal {
		if (character < '0' || character > '9') && !strings.ContainsRune("+-.eE", character) {
			return 0, false
		}
	}
	number, err := strconv.ParseFloat(decimal, 64)
	if errors.Is(err, strconv.ErrRange) {
		return min(number, math.MaxFloat64), true
	}
	return number, err == nil
}

func joined(header http.Header, name string) string {
	return strings.Join(header.Values(name), ", ")
}

func serverSeconds(header http.Header, now time.Time) float64 {
	if milliseconds, ok := retryNumber(joined(header, millisecondsHeader)); ok {
		return milliseconds / millisecondsPerSecond
	}
	value := joined(header, retryHeader)
	if seconds, ok := retryNumber(value); ok {
		return seconds
	}
	date, err := http.ParseTime(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return date.Sub(now).Seconds()
}

func shouldRetry(reply Reply) bool {
	switch joined(reply.Header, retryChoice) {
	case "true":
		return true
	case "false":
		return false
	}
	switch reply.Status {
	case http.StatusRequestTimeout, http.StatusConflict, http.StatusTooManyRequests:
		return true
	}
	return reply.Status >= http.StatusInternalServerError
}

func (client *Client) retryWait(reply Reply, attempt int) (time.Duration, bool) {
	seconds := serverSeconds(reply.Header, time.Now())
	limit := client.limits.RefuseWaitOver.Seconds()
	if limit > 0 && seconds > limit && !math.IsInf(seconds, 1) {
		return 0, false
	}
	if !shouldRetry(reply) {
		return 0, false
	}
	if seconds > 0 && (limit == 0 || seconds <= limit) {
		return time.Duration(min(seconds, serverLimit.Seconds()) * float64(time.Second)), true
	}
	return client.backoff(attempt), true
}

func (client *Client) backoff(attempt int) time.Duration {
	delay := firstWait
	for i := 0; i < attempt && delay < longestBackoff; i++ {
		delay *= 2
	}
	return time.Duration(float64(delay) * (1 - jitterShare*client.random()))
}

func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
