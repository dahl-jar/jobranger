package logs

import (
	"os"
	"syscall"
	"time"

	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

const keepDays = 14

func (writer *Writer) RemoveOldDays() {
	files, err := os.ReadDir(writer.dir)
	if err != nil {
		return
	}
	year, month, day := writer.now().Date()
	cutoff := time.Date(year, month, day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -keepDays)
	removed := 0
	for _, file := range files {
		if removeExpired(writer.dir, file.Name(), cutoff) {
			removed++
		}
	}
	if removed > 0 {
		writer.write(&summary{
			Level: "info", Logger: pruneLogger, Event: "logs.pruned",
			Removed:  removed,
			KeepDays: keepDays,
		})
	}
}

func removeExpired(dir, name string, cutoff time.Time) bool {
	date, err := time.Parse(dayLayout, name)
	if err != nil || date.Year() < 1 || !date.Before(cutoff) {
		return false
	}
	path := privatefiles.ChildPath(dir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return syscall.Unlink(path) == nil
}
