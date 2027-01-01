package webrequests

import (
	"context"
	"net/http"
	"sync"
	"time"
)

const (
	FinnWebHost      = "www.finn.no"
	finnInterval     = 2 * time.Second
	linkedInInterval = 3 * time.Second
	navInterval      = 500 * time.Millisecond
	navBurst         = 4
	otherInterval    = time.Second
	otherBurst       = 2

	busyDelay    = 30 * time.Second
	failureDelay = 10 * time.Second
)

type hostLimits struct {
	mutex    sync.Mutex
	arrivals map[string]time.Time
}

func spacing(host string) (interval, tolerance time.Duration) {
	switch host {
	case FinnWebHost:
		return finnInterval, 0
	case "www.linkedin.com":
		return linkedInInterval, 0
	case "pam-stilling-feed.nav.no":
		return navInterval, navInterval * (navBurst - 1)
	default:
		return otherInterval, otherInterval * (otherBurst - 1)
	}
}

func (limits *hostLimits) reserve(host string, maxWait time.Duration) (time.Time, error) {
	interval, tolerance := spacing(host)

	limits.mutex.Lock()
	defer limits.mutex.Unlock()

	now := time.Now()
	arrival := limits.arrivals[host]
	if arrival.Before(now) {
		arrival = now
	}

	start := arrival.Add(-tolerance)
	if maxWait > 0 && start.Sub(now) > maxWait {
		return time.Time{}, ErrHostBusy
	}

	limits.arrivals[host] = arrival.Add(interval)
	return start, nil
}

func (limits *hostLimits) wait(ctx context.Context, host string, maxWait time.Duration) error {
	start, err := limits.reserve(host, maxWait)
	if err != nil {
		return err
	}

	if remaining := time.Until(start); remaining > 0 {
		timer := time.NewTimer(remaining)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
		}
	}

	return ctx.Err()
}

func (limits *hostLimits) delay(host string, duration time.Duration) {
	_, tolerance := spacing(host)

	limits.mutex.Lock()
	defer limits.mutex.Unlock()

	arrival := time.Now().Add(duration + tolerance)
	if arrival.After(limits.arrivals[host]) {
		limits.arrivals[host] = arrival
	}
}

func (limits *hostLimits) answered(host string, response *http.Response) {
	status := response.StatusCode
	if status != http.StatusTooManyRequests && status < http.StatusInternalServerError {
		return
	}

	duration, ok := retryAfter(response.Header.Get("Retry-After"), time.Now())
	if !ok {
		duration = failureDelay
		if status == http.StatusTooManyRequests {
			duration = busyDelay
		}
	}

	limits.delay(host, duration)
}
