package privatefilestests

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

func TestShouldPreserveExistingNames(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "f")

	created, err := privatefiles.CreateNew(path)

	checkFile(t, err)
	if !created {
		t.Fatal("new file not claimed")
	}
	wantMode(t, path, 0o600)
	wantContents(t, path, "")

	seedFile(t, path, "old", 0o644)
	makeUnsafeEntries(t, dir)
	for _, name := range []string{"f", "dangling", "folder", "pipe"} {
		t.Run("should keep "+name, func(t *testing.T) {
			t.Parallel()
			entry := filepath.Join(dir, name)
			before, err := os.Lstat(entry)
			checkFile(t, err)

			created, err := privatefiles.CreateNew(entry)

			checkFile(t, err)
			if created {
				t.Errorf("claimed existing %s", entry)
			}
			after, err := os.Lstat(entry)
			checkFile(t, err)
			if !os.SameFile(before, after) || before.Mode() != after.Mode() {
				t.Errorf("changed %s", entry)
			}
			wantContents(t, path, "old")
			wantLink(t, filepath.Join(dir, "dangling"), "missing")
		})
	}
}

func makeUnsafeEntries(t *testing.T, dir string) {
	t.Helper()
	checkFile(t, os.Symlink("f", filepath.Join(dir, "link")))
	checkFile(t, os.Symlink("missing", filepath.Join(dir, "dangling")))
	checkFile(t, os.Mkdir(filepath.Join(dir, "folder"), 0o700))
	checkFile(t, syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600))
}

func claimDatabase(t *testing.T, path string) error {
	t.Helper()
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	checkFile(t, err)
	t.Cleanup(func() { checkFile(t, file.Close()) })
	return syscall.FcntlFlock(file.Fd(), syscall.F_SETLK, &syscall.Flock_t{Type: syscall.F_WRLCK})
}

func TestShouldKeepDatabaseLocks(t *testing.T) {
	t.Parallel()
	if os.Getenv("PRIVATE_SCENARIO") == "lock" {
		err := claimDatabase(t, filepath.Join(os.Getenv("PRIVATE_DIR"), "db"))

		if !errors.Is(err, syscall.EACCES) && !errors.Is(err, syscall.EAGAIN) {
			t.Fatalf("competing lock = %v, want contention", err)
		}
		return
	}
	for name, mode := range map[string]fs.FileMode{"group read": 0o740, "setgid": fs.ModeSetgid | 0o600} {
		t.Run("should clear "+name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "db")
			seedFile(t, path, "v2", mode)
			wantMode(t, path, mode)
			checkFile(t, claimDatabase(t, path))
			var events changes

			err := privatefiles.CheckExisting(path, events.record)

			checkFile(t, err)
			wantMode(t, path, 0o600)
			events.want(t, privatefiles.Tightened{Name: "db"})

			err = runChild(t, "lock", dir)

			checkFile(t, err)
			wantContents(t, path, "v2")
		})
	}
}

func TestShouldTightenExposedReads(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	checkFile(t, os.Chmod(dir, 0o755))
	path := filepath.Join(dir, "f")
	seedFile(t, path, "a", 0o644)
	var events changes

	for range 2 {
		file, err := privatefiles.Open(path, events.record)

		checkFile(t, err)
		data, err := io.ReadAll(file)
		checkFile(t, file.Close())
		checkFile(t, err)
		if string(data) != "a" {
			t.Errorf("read %q, want a", data)
		}
		wantMode(t, path, 0o600)
	}

	checkFile(t, os.Chmod(path, 0o700))

	file, err := privatefiles.Open(path, events.record)

	checkFile(t, err)
	checkFile(t, file.Close())
	wantMode(t, path, 0o700)
	wantMode(t, dir, 0o755)
	events.want(t, privatefiles.Tightened{Name: "f"})
}

func TestShouldAppendToPrivateFiles(t *testing.T) {
	t.Parallel()
	for name, mode := range map[string]fs.FileMode{"exposed": 0o644, "executable": 0o700} {
		t.Run("should tighten "+name+" files", func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "f")
			seedFile(t, path, "a", mode)
			var events changes

			file, err := privatefiles.OpenAppend(path, events.record)

			checkFile(t, err)
			_, err = file.Seek(0, io.SeekStart)
			checkFile(t, err)
			_, err = file.WriteString("b")
			checkFile(t, file.Close())
			checkFile(t, err)
			wantContents(t, path, "ab")
			wantMode(t, path, 0o600)
			if mode == 0o644 {
				events.want(t, privatefiles.Tightened{Name: "f"})
			} else {
				events.want(t)
			}
		})
	}
}

func TestShouldRefuseUnsafePaths(t *testing.T) {
	t.Parallel()
	if os.Getenv("PRIVATE_SCENARIO") != "unsafe" {
		dir := t.TempDir()
		makeUnsafeEntries(t, dir)
		seedFile(t, filepath.Join(dir, "f"), "old", 0o644)

		err := runChild(t, "unsafe", dir)

		checkFile(t, err)
		wantContents(t, filepath.Join(dir, "f"), "old")
		wantMode(t, filepath.Join(dir, "f"), 0o644)
		wantLink(t, filepath.Join(dir, "link"), "f")
		wantLink(t, filepath.Join(dir, "dangling"), "missing")
		wantEntries(t, dir, "link", "dangling", "pipe", "folder", "f")
		return
	}
	for name, reason := range map[string]string{"link": "symbolic link", "dangling": "symbolic link", "pipe": "not a regular file", "folder": "not a regular file"} {
		t.Run("should refuse "+name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(os.Getenv("PRIVATE_DIR"), name)
			before, err := os.Lstat(path)
			checkFile(t, err)

			for _, open := range []func(string, privatefiles.Report) (*os.File, error){privatefiles.Open, privatefiles.OpenAppend} {
				file, err := open(path, nil)

				if file != nil {
					checkFile(t, file.Close())
				}
				wantReason(t, err, path, reason)
			}

			err = privatefiles.CheckExisting(path, nil)

			wantReason(t, err, path, reason)
			after, err := os.Lstat(path)
			checkFile(t, err)
			if !os.SameFile(before, after) || before.Mode() != after.Mode() {
				t.Errorf("changed %s", path)
			}
		})
	}
}

func TestShouldKeepTheOpenCause(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "f")

	_, openErr := privatefiles.Open(path, nil)
	checkErr := privatefiles.CheckExisting(path, nil)

	for _, failure := range []error{openErr, checkErr} {
		wantReason(t, failure, path, "open failed errno=2")
		wantCause(t, failure, fs.ErrNotExist)
	}

	parent := filepath.Join(dir, "d")
	path = filepath.Join(parent, "f")

	created, err := privatefiles.CreateNew(path)

	if created {
		t.Error("claimed file under missing parent")
	}
	wantReason(t, err, path, "open failed errno=2")
	wantCause(t, err, fs.ErrNotExist)

	checkFile(t, os.Symlink("d", parent))

	_, err = privatefiles.Open(path, nil)

	wantReason(t, err, path, "symbolic link")
	wantCause(t, err, syscall.ELOOP)
}

func TestShouldRestoreMaskedPermissions(t *testing.T) {
	t.Parallel()
	if os.Getenv("PRIVATE_SCENARIO") != "mask" {
		err := runChild(t, "mask", t.TempDir())

		checkFile(t, err)
		return
	}
	previous := syscall.Umask(0o777)
	defer syscall.Umask(previous)
	parent := filepath.Join(os.Getenv("PRIVATE_DIR"), "a")
	dir := filepath.Join(parent, "b")
	path := filepath.Join(dir, "f")
	var events changes

	err := privatefiles.CreateParent(path, events.record)

	checkFile(t, err)

	created, err := privatefiles.CreateNew(path)

	checkFile(t, err)
	if !created {
		t.Fatal("did not create f")
	}

	file, err := privatefiles.OpenAppend(filepath.Join(dir, "g"), events.record)

	checkFile(t, err)
	checkFile(t, file.Close())

	err = privatefiles.Write(filepath.Join(dir, "h"), []byte("x"), events.record)

	checkFile(t, err)
	wantMode(t, parent, 0o700)
	wantMode(t, dir, 0o700)
	for _, name := range []string{"f", "g", "h"} {
		wantMode(t, filepath.Join(dir, name), 0o600)
	}
	events.want(t)
}
