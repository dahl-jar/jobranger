package logs

import (
	"bytes"
	"encoding/json"
	"time"
)

const (
	timestampLayout = "2006-01-02T15:04:05-07:00"
	dayLayout       = time.DateOnly + ".jsonl"
	settingsLogger  = "commands.configShow"
	pruneLogger     = "logs.removeOldDays"
)

type Writer struct {
	dir string
	now func() time.Time
}

type Failure string

const (
	ConfigMissing Failure = "config_missing"
	ConfigInvalid Failure = "config_invalid"
	OutputFailed  Failure = "output_failed"
)

type entry struct {
	Timestamp string  `json:"ts"`
	Level     string  `json:"level"`
	Logger    string  `json:"logger"`
	Event     string  `json:"event"`
	RunID     *string `json:"run_id"`
}

type warning struct {
	entry
	Failure Failure `json:"failure"`
}

type summary struct {
	entry
	Removed  int `json:"removed"`
	KeepDays int `json:"keep_days"`
}

func New(dir string, now func() time.Time) *Writer {
	return &Writer{dir: dir, now: now}
}

func (writer *Writer) SettingsReadFailed(failure Failure) {
	switch failure {
	case ConfigMissing, ConfigInvalid, OutputFailed:
		writer.write(&warning{
			entry:   entry{Level: "warning", Logger: settingsLogger, Event: "settings.read_failed"},
			Failure: failure,
		})
	}
}

func (record *entry) setTimestamp(now time.Time) {
	record.Timestamp = now.Format(timestampLayout)
}

func (writer *Writer) write(record interface{ setTimestamp(time.Time) }) {
	now := writer.now()
	record.setTimestamp(now)
	line, err := json.Marshal(record)
	if err != nil {
		return
	}
	line = bytes.ReplaceAll(line, []byte("+"), []byte(`\u002B`))
	appendLine(writer.dir, now.Format(dayLayout), append(line, '\n'))
}
