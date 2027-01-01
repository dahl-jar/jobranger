package jobsources

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	failedSuffix = "_failed_ads"
	retryLimit   = 7 * 24 * time.Hour
)

type failedAd struct {
	Since     time.Time `json:"since"`
	Title     string    `json:"title,omitempty"`
	Company   string    `json:"company,omitempty"`
	Location  string    `json:"location,omitempty"`
	Published *string   `json:"published,omitempty"`
}

type failedAds map[string]failedAd

func loadFailedAds(input Input, source string) failedAds {
	var failed failedAds
	raw := input.Places[source+failedSuffix]
	if raw == "" || json.Unmarshal([]byte(raw), &failed) != nil || failed == nil {
		return make(failedAds)
	}

	return failed
}

func (failed failedAds) add(input Input, source, adID string, card failedAd, err error) {
	if adRemoved(err) {
		failed.remove(adID)
		return
	}

	card.Since = input.RunStarted.UTC()
	if previous, exists := failed[adID]; exists {
		card.Since = previous.Since
	}

	if input.RunStarted.Sub(card.Since) >= retryLimit {
		input.Log.PageAbandoned(source, adID)
		failed.remove(adID)
		return
	}

	failed[adID] = card
}

func adRemoved(err error) bool {
	status, ok := errors.AsType[*webrequests.StatusError](err)
	if !ok {
		return false
	}

	return status.Status == http.StatusNotFound || status.Status == http.StatusGone
}

func (failed failedAds) remove(adID string) {
	delete(failed, adID)
}

func (failed failedAds) save(source string, places map[string]string) error {
	encoded, err := json.Marshal(failed)
	if err != nil {
		return err
	}

	places[source+failedSuffix] = string(encoded)
	return nil
}
