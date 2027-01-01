package jobsources

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	pagetext "github.com/dahl-jar/jobranger/cli/internal/page-text"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	linkedInSearchURL     = "https://www.linkedin.com/jobs-guest/jobs/api/seeMoreJobPostings/search"
	linkedInPostingURL    = "https://www.linkedin.com/jobs-guest/jobs/api/jobPosting/"
	linkedInViewURL       = "https://www.linkedin.com/jobs/view/"
	norwayGeoID           = "103819153"
	linkedInPageSize      = 10
	linkedInPageLimit     = 10
	linkedInPrefix        = LinkedIn + ":"
	linkedInPostingFailed = "linkedin posting failed"
)

type linkedInSource struct{}

func (linkedInSource) Name() string {
	return LinkedIn
}

func (linkedInSource) Fetch(ctx context.Context, input Input) (Batch, error) {
	batch := Batch{Source: LinkedIn, SeenIDs: make(map[string]bool)}
	failed := loadFailedAds(input, LinkedIn)
	cards, err := searchLinkedIn(ctx, input, failed)
	if err != nil {
		return linkedInFailure(ctx, batch, "linkedin search failed", err)
	}

	for _, card := range cards {
		if err := ctx.Err(); err != nil {
			return linkedInFailure(ctx, batch, linkedInPostingFailed, err)
		}
		if card.skip(input) {
			failed.remove(card.id)
			continue
		}

		ad, keep, err := readLinkedInPosting(ctx, input, card)
		if stopped := ctx.Err(); stopped != nil {
			return linkedInFailure(ctx, batch, linkedInPostingFailed, stopped)
		}
		if err != nil {
			input.Log.LinkedInPostingFailed(card.id, sourceFailure(err))
			if status, ok := errors.AsType[*webrequests.StatusError](err); ok && status.Status == http.StatusTooManyRequests {
				return linkedInFailure(ctx, batch, linkedInPostingFailed, err)
			}
			failed.add(input, LinkedIn, card.id, card.failedAd, err)
			continue
		}

		failed.remove(card.id)
		if keep {
			batch.Ads = append(batch.Ads, ad)
			batch.SeenIDs[card.id] = true
		}
	}

	return finishLinkedIn(ctx, input, batch, failed)
}

func searchLinkedIn(ctx context.Context, input Input, failed failedAds) ([]linkedInCard, error) {
	since := startTime(input, linkedInWindowKey)
	seconds := int64(input.RunStarted.Sub(since) / time.Second)
	found := make(map[string]bool)
	var cards []linkedInCard

	for _, keyword := range input.Plan.LinkedInKeywords {
		for page := range linkedInPageLimit {
			address := linkedInSearchAddress(keyword, seconds, page*linkedInPageSize)
			body, err := readLinkedInPage(ctx, input.Client, address)
			if err != nil {
				return nil, err
			}
			results, err := linkedInCards(body)
			if err != nil {
				return nil, err
			}
			if len(results) == 0 {
				break
			}
			for _, card := range results {
				if !found[card.id] {
					found[card.id] = true
					cards = append(cards, card)
				}
			}
		}
	}

	for _, adID := range slices.Sorted(maps.Keys(failed)) {
		if !found[adID] {
			cards = append(cards, linkedInCard{id: adID, failedAd: failed[adID]})
		}
	}
	return cards, nil
}

func linkedInSearchAddress(keyword string, seconds int64, start int) string {
	escaped := escapeParameter(keyword)
	return fmt.Sprintf("%s?keywords=%s&geoId=%s&f_TPR=r%d&start=%d",
		linkedInSearchURL, escaped, norwayGeoID, seconds, start)
}

func readLinkedInPage(ctx context.Context, client *webrequests.Client, address string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	body, err := client.Page(ctx, webrequests.Request{URL: address})
	if stopped := ctx.Err(); stopped != nil {
		return "", stopped
	}
	if err != nil {
		return "", err
	}
	return pagetext.ValidText(body), nil
}

func readLinkedInPosting(ctx context.Context, input Input, card linkedInCard) (ads.Ad, bool, error) {
	address := linkedInPostingURL + strings.TrimPrefix(card.id, linkedInPrefix)
	page, err := readLinkedInPage(ctx, input.Client, address)
	if err != nil {
		return ads.Ad{}, false, err
	}

	description, keep, err := linkedInPosting(page)
	if err != nil || !keep {
		return ads.Ad{}, false, err
	}
	return card.ad(description), true, nil
}

func (card linkedInCard) ad(description string) ads.Ad {
	sourceID := strings.TrimPrefix(card.id, linkedInPrefix)
	address := linkedInViewURL + sourceID
	return ads.Ad{
		ID:          card.id,
		Source:      LinkedIn,
		SourceID:    sourceID,
		Title:       card.Title,
		Company:     card.Company,
		Location:    card.Location,
		Published:   card.Published,
		URL:         address,
		ApplyURL:    &address,
		Description: &description,
	}
}

func linkedInFailure(ctx context.Context, batch Batch, reason string, cause error) (Batch, error) {
	batch.Places = nil
	if ctx.Err() == nil {
		return Batch{}, &FailedError{Reason: reason, Batch: &batch, Cause: cause}
	}
	batch.Partial = true
	return batch, nil
}

func finishLinkedIn(ctx context.Context, input Input, batch Batch, failed failedAds) (Batch, error) {
	batch.Places = map[string]string{linkedInWindowKey: advancedTime(input.RunStarted)}
	if err := failed.save(LinkedIn, batch.Places); err != nil {
		return linkedInFailure(ctx, batch, "linkedin failed ads not saved", err)
	}
	if err := ctx.Err(); err != nil {
		return linkedInFailure(ctx, batch, linkedInPostingFailed, err)
	}
	return batch, nil
}

func (card linkedInCard) skip(input Input) bool {
	return input.KnownIDs[card.id] || !input.Plan.TitleMatches(card.Title) || input.Plan.SkipsTitle(card.Title)
}
