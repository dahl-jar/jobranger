package privatefilestests

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"

	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

func TestShouldPublishCompleteFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	checkFile(t, os.Chmod(dir, 0o755))
	seedFile(t, path, "old", 0o644)
	held, err := os.Open(path)
	checkFile(t, err)
	t.Cleanup(func() { checkFile(t, held.Close()) })

	err = privatefiles.WriteThroughLink(path, []byte{0, 0xff, 10}, nil)

	checkFile(t, err)
	data, err := io.ReadAll(held)
	checkFile(t, err)
	if string(data) != "old" {
		t.Errorf("held file contains %q, want old", data)
	}
	wantContents(t, path, "\x00\xff\n")
	wantMode(t, path, 0o600)
	wantMode(t, dir, 0o700)
	wantEntries(t, dir, "f")
}

func TestShouldReplaceNonFolderEntries(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"link", "pipe", "folder"} {
		t.Run("should write over only a file entry: "+kind, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "f")
			target := filepath.Join(dir, "g")
			switch kind {
			case "link":
				seedFile(t, target, "old", 0o644)
				checkFile(t, os.Symlink("g", path))
			case "pipe":
				checkFile(t, syscall.Mkfifo(path, 0o600))
			case "folder":
				checkFile(t, os.Mkdir(path, 0o700))
				seedFile(t, filepath.Join(path, "x"), "old", 0o600)
			}

			err := privatefiles.Write(path, []byte("new"), nil)

			if kind == "folder" {
				var failure *os.LinkError
				if !errors.As(err, &failure) || failure.Op != "rename" || failure.New != path {
					t.Fatalf("want rename failure, got %v", err)
				}
				wantEntries(t, dir, "f")
				wantEntries(t, path, "x")
				wantContents(t, filepath.Join(path, "x"), "old")
				return
			}
			checkFile(t, err)
			info, err := os.Lstat(path)
			checkFile(t, err)
			if !info.Mode().IsRegular() {
				t.Fatalf("replacement mode %v", info.Mode())
			}
			wantMode(t, path, 0o600)
			wantContents(t, path, "new")
			if kind == "link" {
				wantContents(t, target, "old")
				wantMode(t, target, 0o644)
				wantEntries(t, dir, "f", "g")
			} else {
				wantEntries(t, dir, "f")
			}
		})
	}
}

func linkedFolders(t *testing.T) (string, string) {
	t.Helper()
	top := t.TempDir()
	dir := filepath.Join(top, "d")
	other := filepath.Join(top, "e")
	for _, folder := range []string{dir, other} {
		checkFile(t, os.Mkdir(folder, 0o700))
		checkFile(t, os.Chmod(folder, 0o755))
	}
	return dir, other
}

func TestShouldKeepLinkedFoldersUnchanged(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"missing", "present", "linked parent"} {
		t.Run("should write to the target: "+kind, func(t *testing.T) {
			t.Parallel()
			dir, other := linkedFolders(t)
			path := filepath.Join(dir, "f")
			var events changes
			realDir := filepath.Join(dir, "other/real")
			target := filepath.Join(other, "h")
			if kind == "linked parent" {
				checkFile(t, os.MkdirAll(filepath.Join(dir, "other/sub"), 0o700))
				checkFile(t, os.Mkdir(realDir, 0o700))
				checkFile(t, os.Symlink("other/sub", filepath.Join(dir, "linkdir")))
				checkFile(t, os.Symlink("linkdir/../real/h", path))
			} else {
				if kind == "present" {
					seedFile(t, target, "old", 0o644)
				}
				checkFile(t, os.Symlink("../e/g", path))
				checkFile(t, os.Symlink("h", filepath.Join(other, "g")))
			}

			err := privatefiles.WriteThroughLink(path, []byte("new"), events.record)

			checkFile(t, err)
			if kind == "linked parent" {
				wantContents(t, filepath.Join(realDir, "h"), "new")
				wantEntries(t, realDir, "h")
				wantEntries(t, dir, "f", "linkdir", "other")
				wantLink(t, path, "linkdir/../real/h")
			} else {
				wantLink(t, path, "../e/g")
				wantLink(t, filepath.Join(other, "g"), "h")
				wantContents(t, target, "new")
				wantMode(t, target, 0o600)
				wantEntries(t, dir, "f")
				wantEntries(t, other, "g", "h")
			}
			events.want(t)
			wantMode(t, dir, 0o755)
			wantMode(t, other, 0o755)
		})
	}
}

func TestShouldStopAtMissingTargetFolders(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"missing/g", "g/", "g/.", "g/.."} {
		t.Run("should refuse "+target, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "f")
			checkFile(t, os.Symlink(target, path))

			err := privatefiles.WriteThroughLink(path, []byte("new"), nil)

			if target == "missing/g" {
				wantCause(t, err, syscall.ENOENT)
			} else {
				wantReason(t, err, path, "not a regular file")
				wantCause(t, err, syscall.EISDIR)
			}
			wantEntries(t, dir, "f")
			wantLink(t, path, target)
		})
	}
}

func TestShouldStopAtALinkCycle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	checkFile(t, os.Symlink("g", path))
	checkFile(t, os.Symlink("f", filepath.Join(dir, "g")))

	err := privatefiles.WriteThroughLink(path, []byte("new"), nil)

	wantReason(t, err, path, "symbolic link")
	wantCause(t, err, syscall.ELOOP)
	wantEntries(t, dir, "f", "g")
	wantLink(t, path, "g")
	wantLink(t, filepath.Join(dir, "g"), "f")
}

func TestShouldRemoveOnlyMatchingTemps(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"g", ".a[1].x.tmp", ".a[1].abc.xyz.tmp", ".a[1]..tmp", ".a[1].tmp", ".a1.x.tmp", ".a[1].x"} {
		seedFile(t, filepath.Join(dir, name), "old", 0o600)
	}
	checkFile(t, os.Symlink("g", filepath.Join(dir, ".a[1].l.tmp")))
	checkFile(t, os.Mkdir(filepath.Join(dir, ".a[1].d.tmp"), 0o700))

	err := privatefiles.RemoveLeftovers(filepath.Join(dir, "a[1]"))

	checkFile(t, err)

	err = privatefiles.RemoveLeftovers(filepath.Join(dir, "missing/f"))

	checkFile(t, err)
	wantContents(t, filepath.Join(dir, "g"), "old")
	wantEntries(t, dir, "g", ".a[1].tmp", ".a1.x.tmp", ".a[1].x", ".a[1].d.tmp")

	t.Chdir(dir)
	seedFile(t, ".private.1.tmp", "old", 0o600)
	checkFile(t, os.Chmod(dir, 0o500))

	err = privatefiles.RemoveLeftovers("private")

	checkFile(t, os.Chmod(dir, 0o700))
	if err == nil || err.Error() != "unlink .private.1.tmp: permission denied" {
		t.Errorf("remove leftovers: %v", err)
	}
}

func TestShouldKeepOldBytesWhenWritingFails(t *testing.T) {
	t.Parallel()
	if os.Getenv("PRIVATE_SCENARIO") != "limit" {
		dir := t.TempDir()
		path := filepath.Join(dir, "f")
		seedFile(t, path, "old", 0o600)

		err := runChild(t, "limit", dir)

		checkFile(t, err)
		wantEntries(t, dir, "f")
		wantContents(t, path, "old")
		return
	}
	signal.Ignore(syscall.SIGXFSZ)
	var limit syscall.Rlimit
	checkFile(t, syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit))
	previous := limit
	limit.Cur = 1
	checkFile(t, syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit))
	defer func() { checkFile(t, syscall.Setrlimit(syscall.RLIMIT_FSIZE, &previous)) }()

	err := privatefiles.Write(filepath.Join(os.Getenv("PRIVATE_DIR"), "f"), []byte("new"), nil)

	wantCause(t, err, syscall.EFBIG)
}

func TestShouldKeepNewBytesWhenFolderOpenFails(t *testing.T) {
	t.Parallel()
	top, err := filepath.EvalSymlinks(t.TempDir())
	checkFile(t, err)
	dir := filepath.Join(top, "e")
	checkFile(t, os.Mkdir(dir, 0o700))
	target := filepath.Join(dir, "h")
	seedFile(t, target, "old", 0o600)
	path := filepath.Join(top, "f")
	checkFile(t, os.Symlink("e/h", path))
	checkFile(t, os.Chmod(dir, 0o300))

	err = privatefiles.WriteThroughLink(path, []byte("new"), nil)

	checkFile(t, os.Chmod(dir, 0o700))
	wantCause(t, err, syscall.EACCES)
	wantFolderError(t, err, dir, false, "open "+dir+": "+syscall.EACCES.Error())
	wantEntries(t, dir, "h")
	wantContents(t, target, "new")
	wantLink(t, path, "e/h")
}

func TestShouldWriteThroughLinkedParent(t *testing.T) {
	t.Parallel()
	dir, other := linkedFolders(t)
	checkFile(t, os.Mkdir(filepath.Join(other, "sub"), 0o700))
	checkFile(t, os.Symlink("../e/sub", filepath.Join(dir, "link")))

	err := privatefiles.Write(dir+"/link/../private", []byte("new"), nil)

	checkFile(t, err)
	wantMode(t, other, 0o700)
	wantMode(t, dir, 0o755)
	wantContents(t, filepath.Join(other, "private"), "new")
	wantEntries(t, dir, "link")
	wantEntries(t, other, "private", "sub")
}
