package privatefilestests

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

func TestShouldMakeOnlyNewFoldersPrivate(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	checkFile(t, os.Chmod(top, 0o755))
	parent := filepath.Join(top, "a")
	dir := filepath.Join(parent, "b")
	var events changes

	err := privatefiles.CreateParent(filepath.Join(dir, "f"), events.record)

	checkFile(t, err)
	wantMode(t, top, 0o755)
	wantMode(t, parent, 0o700)
	wantMode(t, dir, 0o700)
	wantEntries(t, dir)
	events.want(t)
}

func TestShouldReportOnlyTheExposedFolder(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	dir := filepath.Join(top, "real")
	checkFile(t, os.Chmod(top, 0o755))
	checkFile(t, os.Mkdir(dir, 0o700))
	checkFile(t, os.Chmod(dir, 0o755))
	checkFile(t, os.Symlink("real", filepath.Join(top, "d")))
	var events changes

	for range 2 {
		err := privatefiles.CreateParent(filepath.Join(top, "d/f"), events.record)

		checkFile(t, err)
	}
	wantMode(t, dir, 0o700)
	wantMode(t, top, 0o755)
	events.want(t, privatefiles.Tightened{Name: "d", Folder: true})
}

func TestShouldNameTheBlockingFile(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"file", "link"} {
		t.Run("should preserve the "+name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "a")
			target := path
			if name == "link" {
				target = filepath.Join(dir, "target")
				checkFile(t, os.Symlink(target, path))
			}
			seedFile(t, target, "old", 0o644)
			child := filepath.Join(path, "b")
			var events changes

			folderErr := privatefiles.RequireWritableFolder(child)

			wantFolderError(t, folderErr, path, true, "a file is at the folder path")

			err := privatefiles.CreateParent(filepath.Join(child, "f"), events.record)

			wantFolderError(t, err, child, false, "stat "+child+": "+syscall.ENOTDIR.Error())

			err = privatefiles.CreateParent(filepath.Join(path, "f"), events.record)

			wantFolderError(t, err, path, false, syscall.ENOTDIR.Error())
			wantCause(t, err, syscall.ENOTDIR)
			wantContents(t, target, "old")
			wantMode(t, target, 0o644)
			if name == "link" {
				wantLink(t, path, target)
			}
			events.want(t)
		})
	}
}

func TestShouldLeaveMissingFoldersAbsent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	checkFile(t, os.Chmod(dir, 0o700))
	path := filepath.Join(dir, "missing")

	err := privatefiles.RequireWritableFolder(path)

	checkFile(t, err)
	wantEntries(t, dir)

	checkFile(t, os.Chmod(dir, 0o500))

	err = privatefiles.RequireWritableFolder(path)

	wantFolderError(t, err, dir, false, "folder is not writable")
	wantEntries(t, dir)
}

func TestShouldRejectFoldersAtFilePaths(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	checkFile(t, os.Symlink(dir, link))

	for _, path := range []string{dir, link} {
		err := privatefiles.RequireNoFolderAt(path)

		wantReason(t, err, path, "not a regular file")
		wantCause(t, err, syscall.EISDIR)
	}

	path := filepath.Join(dir, "f")

	err := privatefiles.RequireNoFolderAt(path)

	checkFile(t, err)

	seedFile(t, path, "old", 0o600)

	err = privatefiles.RequireNoFolderAt(path)

	checkFile(t, err)

	cycle := filepath.Join(dir, "cycle")
	checkFile(t, os.Symlink("cycle", cycle))

	err = privatefiles.RequireNoFolderAt(cycle)

	checkFile(t, err)

	err = privatefiles.RequireWritableFolder(cycle)

	checkFile(t, err)
}
