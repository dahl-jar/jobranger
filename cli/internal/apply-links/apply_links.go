package applylinks

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	pendingLimit = 60
	allDueLinks  = -1
	recheckAge   = 7 * 24 * time.Hour
	linkTimeout  = 30 * time.Second
	busyWait     = 10 * time.Second
	linkAttempts = 1

	finnHost      = "finn.no"
	finnApplyPath = "/job-apply/"
	vendHost      = "login.vend.no"
	hubDomain     = "thehub.io"

	expiredMarker = `status:"EXPIRED"`
	stoppedMarker = `status:"STOPPED"`
)

func isFinn(host string) bool {
	return host == finnHost || host == webrequests.FinnWebHost
}

func eligible(address string) bool {
	start, err := url.Parse(address)
	if err != nil || start.Hostname() == "" {
		return false
	}

	if start.Scheme != webrequests.SchemeHTTP && start.Scheme != webrequests.SchemeHTTPS {
		return false
	}

	host := strings.ToLower(start.Hostname())
	if isFinn(host) {
		return strings.HasPrefix(start.EscapedPath(), finnApplyPath)
	}

	return true
}

func hubClosed(host string, body []byte) bool {
	if host != hubDomain && !strings.HasSuffix(host, "."+hubDomain) {
		return false
	}

	return bytes.Contains(body, []byte(expiredMarker)) ||
		bytes.Contains(body, []byte(stoppedMarker))
}

func pageStatus(response webrequests.Response) string {
	switch response.Status {
	case http.StatusNotFound, http.StatusGone:
		return ads.ExpiredStatus
	}

	if response.Status >= http.StatusBadRequest {
		return ads.UnknownStatus
	}

	if response.Status >= http.StatusMultipleChoices {
		return ads.BlockedStatus
	}

	host := strings.ToLower(response.URL.Hostname())
	if isFinn(host) || host == vendHost {
		return ads.SkippedStatus
	}

	if hubClosed(host, response.Body) {
		return ads.ExpiredStatus
	}

	return ads.ActiveStatus
}

func Status(ctx context.Context, client *webrequests.Client, address string) string {
	address = strings.TrimSpace(address)
	if !eligible(address) {
		return ads.SkippedStatus
	}

	linkContext, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()

	response, err := client.Get(linkContext, webrequests.Request{
		URL:         address,
		MaxAttempts: linkAttempts,
		MaxWait:     busyWait,
	})

	if linkContext.Err() != nil {
		return ads.UnknownStatus
	}

	if err == nil {
		return pageStatus(response)
	}

	return failureStatus(err)
}

func failureStatus(err error) string {
	if errors.Is(err, webrequests.ErrHostBusy) {
		return ""
	}

	if _, ok := errors.AsType[*webrequests.RefusedError](err); ok {
		return ads.BlockedStatus
	}

	return ads.UnknownStatus
}

func checkPending(
	ctx context.Context,
	client *webrequests.Client,
	store *ads.Store,
	ad ads.Ad,
	now time.Time,
) (string, error) {
	if ad.ApplyURL == nil {
		return "", nil
	}

	status := Status(ctx, client, *ad.ApplyURL)
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if status == "" {
		return "", nil
	}

	if err := store.SetApplyStatus(ctx, ad.ID, status, now); err != nil {
		return "", err
	}

	return status, nil
}

func UpdatePending(
	ctx context.Context,
	client *webrequests.Client,
	store *ads.Store,
	now time.Time,
	targets config.Targets,
) (map[string]int, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	pending, err := store.PendingApplyChecks(
		ctx,
		now,
		now.Add(-recheckAge),
		allDueLinks,
		targets,
	)
	if err != nil {
		return nil, err
	}

	counts := make(map[string]int)
	remaining := pendingLimit
	for _, ad := range pending {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		status, err := checkPending(ctx, client, store, ad, now)
		if err != nil {
			return nil, err
		}

		if status != "" {
			counts[status]++
			remaining--
			if remaining == 0 {
				break
			}
		}
	}

	return counts, nil
}
