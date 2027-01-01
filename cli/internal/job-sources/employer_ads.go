package jobsources

import (
	"context"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
)

func feedFailure(ctx context.Context, source string, cause error) (Batch, error) {
	if err := ctx.Err(); err != nil {
		return Batch{}, err
	}
	return Batch{}, &FailedError{Reason: source + " failed", Cause: cause}
}

func inNorway(country string) bool {
	switch strings.ToLower(strings.TrimSpace(country)) {
	case "norway", "norge":
		return true
	}
	return false
}

func feedPlaces(places []string) string {
	seen := make(map[string]bool)
	var distinct []string
	for _, place := range places {
		if strings.TrimSpace(place) != "" && !seen[place] {
			seen[place] = true
			distinct = append(distinct, place)
		}
	}
	return strings.Join(distinct, ", ")
}

func employerBatch(ctx context.Context, source string, listings []ads.Ad) (Batch, error) {
	if err := ctx.Err(); err != nil {
		return Batch{}, err
	}
	seen := make(map[string]bool, len(listings))
	listed := make([]string, 0, len(listings))
	for _, listing := range listings {
		if !seen[listing.ID] {
			seen[listing.ID] = true
			listed = append(listed, listing.ID)
		}
	}
	return Batch{Source: source, Ads: listings, SeenIDs: seen, ListedIDs: &listed}, nil
}
