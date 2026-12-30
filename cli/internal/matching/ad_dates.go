package matching

import "time"

const staleDays = 90

func ParseDate(text *string) (time.Time, bool) {
	if text == nil || len(*text) < len(time.DateOnly) {
		return time.Time{}, false
	}
	date, err := time.Parse(time.DateOnly, (*text)[:len(time.DateOnly)])
	if err != nil || date.Year() == 0 {
		return time.Time{}, false
	}
	return date, true
}

func (ad RatedAd) IsStale(today time.Time) bool {
	published, ok := ParseDate(ad.Published)
	year, month, day := today.Date()
	midnight := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return ok && published.Before(midnight.AddDate(0, 0, -staleDays))
}
