package logstests

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/logs"
)

const previousLine = `{"ts":"2026-12-28T00:00:00\u002B00:00","level":"info","logger":"previous","event":"logs.pruned","run_id":null,"removed":1,"keep_days":14}` + "\n"

func TestShouldAppendWarningsToLocalDay(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		zone          string
		offset, hour  int
		timestamp     string
		code          logs.Failure
		text          string
		before, after os.FileMode
		fileBefore    os.FileMode
	}{
		{"UTC", 0, 23, `2026-12-28T23:59:59\u002B00:00`, logs.ConfigMissing, "config_missing", 0o755, 0o700, 0o644},
		{"east", 19800, 0, `2026-12-28T00:59:59\u002B05:30`, logs.ConfigInvalid, "config_invalid", 0o300, 0o300, 0o644},
		{"west", -14400, 23, "2026-12-28T23:59:59-04:00", logs.OutputFailed, "output_failed", 0o700, 0o700, 0o700},
	} {
		t.Run("should append "+tc.text+" in "+tc.zone, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := putDay(t, dir, today, previousLine)
			t.Cleanup(func() { setMode(t, dir, 0o700) })
			setMode(t, dir, tc.before)
			setMode(t, path, tc.fileBefore)
			now := time.Date(2026, 12, 28, tc.hour, 59, 59, 999999999, time.FixedZone(tc.zone, tc.offset))
			writer := logs.New(dir, func() time.Time { return now })
			want := previousLine + `{"ts":"` + tc.timestamp + `","level":"warning","logger":"commands.configShow","event":"settings.read_failed","run_id":null,"failure":"` + tc.text + `"}` + "\n"

			writer.SettingsReadFailed(tc.code)

			wantMode(t, dir, tc.after)
			wantMode(t, path, 0o600)
			wantDay(t, path, want)
		})
	}
}

func TestShouldDropUnknownFailureText(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := putDay(t, dir, today, previousLine)
	writer := logs.New(dir, fixedTime)

	writer.SettingsReadFailed("config_invalid\nemail: user@example.com")

	wantDay(t, path, previousLine)
}

func TestShouldChangeFilesAtMidnight(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	now := time.Date(2026, 12, 28, 23, 59, 59, 0, time.UTC)
	writer := logs.New(dir, func() time.Time { return now })
	writer.SettingsReadFailed(logs.ConfigMissing)
	now = now.Add(time.Second)

	writer.SettingsReadFailed(logs.ConfigInvalid)

	const before = `{"ts":"2026-12-28T23:59:59\u002B00:00","level":"warning","logger":"commands.configShow","event":"settings.read_failed","run_id":null,"failure":"config_missing"}` + "\n"
	const after = `{"ts":"2026-12-29T00:00:00\u002B00:00","level":"warning","logger":"commands.configShow","event":"settings.read_failed","run_id":null,"failure":"config_invalid"}` + "\n"
	wantDay(t, filepath.Join(dir, today), before)
	wantDay(t, filepath.Join(dir, "2026-12-29.jsonl"), after)
}
