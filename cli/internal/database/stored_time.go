package database

import "time"

const (
	secondsLayout = "2006-01-02T15:04:05-07:00"
	microsLayout  = "2006-01-02T15:04:05.000000-07:00"
)

func FormatTime(moment time.Time) string {
	utc := moment.UTC().Truncate(time.Microsecond)
	if utc.Nanosecond() == 0 {
		return utc.Format(secondsLayout)
	}
	return utc.Format(microsLayout)
}

func FormatDate(day time.Time) string {
	return day.Format(time.DateOnly)
}
