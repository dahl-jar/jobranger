package logstests

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/logs"
)

func TestShouldRemoveOnlyExpiredDays(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expired := []string{"2026-12-12.jsonl", "2026-12-13.jsonl"}
	kept := []string{"2026-12-14.jsonl", "2026-12-29.jsonl", "2026-02-30.jsonl", "2026-13-01.jsonl", "0000-01-01.jsonl", "2025-01-01.json", "foreign"}
	for _, name := range expired {
		putDay(t, dir, name, "old")
	}
	for _, name := range kept {
		putDay(t, dir, name, "keep")
	}
	link := filepath.Join(dir, "2026-12-10.jsonl")
	if err := os.Symlink(filepath.Join(dir, "foreign"), link); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "2026-12-11.jsonl")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	writer := logs.New(dir, fixedTime)

	writer.RemoveOldDays()

	wantRetainedDays(t, dir, expired, kept)
	if _, err := os.Readlink(link); err != nil {
		t.Error(err)
	}
	if info, err := os.Lstat(folder); err != nil || !info.IsDir() {
		t.Errorf("dated directory missing: %v", err)
	}
	const want = `{"ts":"2026-12-28T14:15:33\u002B00:00","level":"info","logger":"logs.removeOldDays","event":"logs.pruned","run_id":null,"removed":2,"keep_days":14}` + "\n"
	wantDay(t, filepath.Join(dir, today), want)
}

func wantRetainedDays(t *testing.T, dir string, expired, kept []string) {
	t.Helper()
	for _, name := range expired {
		if _, err := os.Lstat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s not removed: %v", name, err)
		}
	}
	for _, name := range kept {
		wantDay(t, filepath.Join(dir, name), "keep")
	}
}

func TestShouldCountCalendarDaysAcrossClockChanges(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := putDay(t, dir, "2026-10-25.jsonl", "keep")
	now := time.Date(2026, 11, 8, 23, 30, 0, 0, time.FixedZone("west", -5*60*60))
	writer := logs.New(dir, func() time.Time { return now })

	writer.RemoveOldDays()

	wantDay(t, path, "keep")
	if _, err := os.Stat(filepath.Join(dir, "2026-11-08.jsonl")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("unexpected summary: %v", err)
	}
}

func TestShouldLeaveMissingFolderAbsent(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "missing")
	writer := logs.New(dir, fixedTime)

	writer.RemoveOldDays()

	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing folder stat = %v", err)
	}
}

func TestShouldIgnoreFailedRemovals(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root can unlink files in read-only directories")
	}
	dir := t.TempDir()
	first := putDay(t, dir, "2026-12-12.jsonl", "first")
	second := putDay(t, dir, "2026-12-13.jsonl", "second")
	summary := putDay(t, dir, today, previousLine)
	t.Cleanup(func() { setMode(t, dir, 0o700) })
	setMode(t, dir, 0o500)

	output, err := runSilentChild(t, dir, "no")

	wantSilence(t, output, err)
	wantDay(t, first, "first")
	wantDay(t, second, "second")
	wantDay(t, summary, previousLine)
}

func TestShouldPruneAndLogOnlyInTheLinkedFolder(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	target := filepath.Join(root, "other", "sub")
	linked := filepath.Join(root, "other", "logs")
	outer := filepath.Join(root, "logs")
	for _, dir := range []string{target, linked, outer} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	const expired = "2026-12-13.jsonl"
	putDay(t, linked, expired, "old")
	putDay(t, outer, expired, "keep")
	writer := logs.New(link+"/../logs", fixedTime)

	writer.RemoveOldDays()

	wantRetainedDays(t, linked, []string{expired}, nil)
	wantRetainedDays(t, outer, []string{today}, []string{expired})
	const want = `{"ts":"2026-12-28T14:15:33\u002B00:00","level":"info","logger":"logs.removeOldDays","event":"logs.pruned","run_id":null,"removed":1,"keep_days":14}` + "\n"
	wantDay(t, filepath.Join(linked, today), want)
}
