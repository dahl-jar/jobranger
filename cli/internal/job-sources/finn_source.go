package jobsources

import (
	"context"
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	jobtitles "github.com/dahl-jar/jobranger/cli/internal/job-titles"
	pagetext "github.com/dahl-jar/jobranger/cli/internal/page-text"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	finnRoot         = "https://www.finn.no"
	finnSearch       = finnRoot + "/job/search?"
	recentOrder      = "sort=PUBLISHED_DESC"
	recentLimit      = 50
	categoryLimit    = 20
	adsPerPage       = 50
	republicationGap = 2_000_000
)

type finnSource struct{}

func (finnSource) Name() string { return Finn }

func (finnSource) Fetch(ctx context.Context, input Input) (Batch, error) {
	batch := Batch{Source: Finn, Finn: &FinnLists{}, SeenIDs: make(map[string]bool), Places: make(map[string]string), JobTitles: make(map[string]string)}
	var failure *FailedError
	recent, err := recentAds(ctx, input)
	if finnStopped(ctx, err) {
		batch.Partial = true
		return batch, nil
	}
	if err != nil {
		input.Log.FinnRecentFailed(sourceFailure(err))
		failure = &FailedError{Reason: "finn recent scan failed", Batch: &batch, Cause: err}
	} else {
		recent.addRecentAds(input, &batch)
	}

	category, err := categoryAds(ctx, input)
	switch {
	case finnStopped(ctx, err):
		batch.Partial = true
		return batch, nil
	case err != nil:
		input.Log.FinnSearchFailed(sourceFailure(err))
		failure = &FailedError{Reason: "finn category scan failed", Batch: &batch, Cause: err}
	case category.complete && len(category.ids) == 0:
		failure = &FailedError{Reason: "finn category scan returned no ads", Batch: &batch}
	default:
		category.addCategoryAds(input, &batch)
	}
	if !batch.readFinnPages(ctx, input) {
		return batch, nil
	}
	if failure != nil {
		return Batch{}, failure
	}
	return batch, nil
}

type finnScan struct {
	ids      []string
	latest   map[string]ads.Ad
	titles   map[string]string
	oldest   time.Time
	complete bool
}

func newFinnScan() finnScan {
	return finnScan{latest: make(map[string]ads.Ad), titles: make(map[string]string)}
}

func recentAds(ctx context.Context, input Input) (finnScan, error) {
	since := startTime(input, finnSince)
	scan := newFinnScan()
	for page := 1; page <= recentLimit; page++ {
		_, last, err := scan.addPage(ctx, input, recentOrder, page)
		if err != nil {
			return finnScan{}, err
		}
		if page >= last || !scan.oldest.IsZero() && scan.oldest.Before(since) {
			break
		}
	}
	return scan, nil
}

func categoryAds(ctx context.Context, input Input) (finnScan, error) {
	scan := newFinnScan()
	var occupations []string
	for _, code := range input.Plan.FinnOccupations {
		escaped := escapeParameter(code)
		occupations = append(occupations, "occupation="+escaped)
	}
	query := strings.Join(occupations, "&")
	for page := 1; page <= categoryLimit; page++ {
		count, last, err := scan.addPage(ctx, input, query, page)
		if err != nil {
			return finnScan{}, err
		}
		if int64(page)*adsPerPage >= int64(count) || page >= last {
			scan.complete = true
			break
		}
	}
	return scan, nil
}

func (scan *finnScan) addPage(ctx context.Context, input Input, query string, page int) (int, int, error) {
	address := finnSearch + query + "&page=" + strconv.Itoa(page)
	body, err := input.Client.Page(ctx, webrequests.Request{URL: address})
	if err != nil {
		return 0, 0, err
	}
	return scan.readSearch(pagetext.ValidText(body))
}

func (scan *finnScan) addRecentAds(input Input, batch *Batch) {
	batch.Finn.RecentIDs = scan.ids
	if !scan.oldest.IsZero() {
		batch.Finn.WindowStart = &scan.oldest
	}
	batch.Places[finnSince] = advancedTime(input.RunStarted)
	for _, ad := range scan.unseen(input, batch) {
		if input.Plan.TitleMatches(scan.titles[ad.ID]) && !input.Plan.SkipsTitle(ad.Title) {
			batch.Ads = append(batch.Ads, ad)
			batch.Finn.UnlistedIDs = append(batch.Finn.UnlistedIDs, ad.ID)
		}
	}
}

func (scan *finnScan) addCategoryAds(input Input, batch *Batch) {
	batch.Finn.CategoryIDs = scan.ids
	batch.Finn.Complete = scan.complete
	accepted := make(map[string]bool, len(batch.Finn.UnlistedIDs))
	for _, id := range batch.Finn.UnlistedIDs {
		accepted[id] = true
	}
	for _, ad := range scan.unseen(input, batch) {
		if !accepted[ad.ID] {
			batch.Ads = append(batch.Ads, ad)
		}
	}
}

func (scan *finnScan) unseen(input Input, batch *Batch) []ads.Ad {
	var maximum uint64
	for _, id := range scan.ids {
		batch.JobTitles[id] = scan.titles[id]
		batch.SeenIDs[id] = true
		number, _ := numericID(scan.latest[id].SourceID)
		maximum = max(maximum, number)
	}
	var fresh []ads.Ad
	for _, id := range scan.ids {
		if input.KnownIDs[id] {
			continue
		}
		ad := scan.latest[id]
		number, _ := numericID(ad.SourceID)
		ad.Republished = number+republicationGap < maximum
		fresh = append(fresh, ad)
	}
	return fresh
}

func numericID(text string) (uint64, bool) {
	number, err := strconv.ParseUint(text, 10, 64)
	return number, err == nil && number <= math.MaxInt64
}

func finnTargets(pending, fresh []ads.Ad) []ads.Ad {
	positions := make(map[string]int)
	var targets []ads.Ad
	for _, group := range [][]ads.Ad{pending, fresh} {
		for _, ad := range group {
			if ad.Source != Finn {
				continue
			}
			if position, ok := positions[ad.ID]; ok {
				targets[position] = ad
				continue
			}
			positions[ad.ID] = len(targets)
			targets = append(targets, ad)
		}
	}
	return targets
}

func finnPage(ctx context.Context, input Input, ad ads.Ad) (AdPage, error) {
	if level, ok := jobtitles.Level(ad.Title); ok && input.Plan.SkippedLevels[level] {
		return AdPage{Label: &level}, nil
	}
	if !finnAddress(ad.URL) {
		return AdPage{}, nil
	}
	body, err := input.Client.Page(ctx, webrequests.Request{URL: ad.URL})
	if err != nil {
		return AdPage{}, err
	}
	page := pagetext.ValidText(body)
	description, err := finnDescription(page)
	if err != nil {
		return AdPage{}, err
	}
	return AdPage{Description: &description, ApplyURL: finnApplyURL(page)}, nil
}

func finnAddress(raw string) bool {
	address, err := url.Parse(raw)
	if err != nil || !address.IsAbs() {
		return false
	}
	root, err := url.Parse(finnRoot)
	return err == nil && webrequests.SameOrigin(address, root)
}

func (batch *Batch) readFinnPages(ctx context.Context, input Input) bool {
	for _, ad := range finnTargets(input.Pending, batch.Ads) {
		page, err := finnPage(ctx, input, ad)
		if finnStopped(ctx, err) {
			batch.Partial = true
			return false
		}
		if err != nil {
			input.Log.FinnAdTextFailed(ad.ID, sourceFailure(err))
		}
		page.AdID = ad.ID
		batch.Pages = append(batch.Pages, page)
	}
	return true
}

func finnStopped(ctx context.Context, err error) bool {
	return ctx.Err() != nil && errors.Is(err, ctx.Err())
}
