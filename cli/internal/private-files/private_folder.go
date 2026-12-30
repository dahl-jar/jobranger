package privatefiles

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	folderMode   = 0o700
	exposedBits  = 0o077
	writeAccess  = 2
	searchAccess = 1
)

type (
	Tightened struct {
		Name   string
		Folder bool
	}
	Report func(Tightened)
)

func Parent(path string) string {
	if !strings.Contains(path, "..") {
		return filepath.Dir(path)
	}
	switch last := strings.LastIndexByte(path, '/'); last {
	case -1:
		return "."
	case 0:
		return "/"
	default:
		return path[:last]
	}
}

func ChildPath(dir, name string) string {
	if !strings.Contains(dir, "..") {
		return filepath.Join(dir, name)
	}
	return dir + "/" + name
}

func AbsolutePath(path string) (string, error) {
	if !strings.Contains(path, "..") {
		return filepath.Abs(path)
	}
	if filepath.IsAbs(path) {
		return path, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return dir + "/" + path, nil
}

func CreateParent(path string, report Report) error {
	parent := Parent(path)
	dir, err := AbsolutePath(parent)
	if err != nil {
		return &FolderError{Path: parent, Err: err}
	}
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		if err = makeFolder(dir); err != nil {
			return &FolderError{Path: dir, Err: err}
		}
		info, err = os.Stat(dir)
	}
	if err != nil {
		return &FolderError{Path: dir, Err: err}
	}
	if !info.IsDir() {
		return &FolderError{Path: dir, Err: syscall.ENOTDIR}
	}
	if info.Mode()&exposedBits == 0 {
		return nil
	}
	if err := os.Chmod(dir, folderMode); err != nil {
		return &FolderError{Path: dir, Err: err}
	}
	if report != nil {
		report(Tightened{Name: filepath.Base(dir), Folder: true})
	}
	return nil
}

func makeFolder(dir string) error {
	parent := Parent(dir)
	if parent != dir {
		if _, err := os.Stat(parent); errors.Is(err, fs.ErrNotExist) {
			if err := makeFolder(parent); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	err := os.Mkdir(dir, folderMode)
	if errors.Is(err, fs.ErrExist) {
		info, lookupErr := os.Stat(dir)
		if lookupErr != nil {
			return lookupErr
		}
		if !info.IsDir() {
			return syscall.ENOTDIR
		}
		return nil
	}
	if err != nil {
		return err
	}
	return os.Chmod(dir, folderMode)
}

func RequireWritableFolder(dir string) error {
	path, err := AbsolutePath(dir)
	if err != nil {
		return &FolderError{Path: dir, Err: err}
	}
	for {
		info, err := os.Stat(path)
		if err == nil {
			if !info.IsDir() {
				return &FolderError{Path: path, IsFile: true, Err: errors.New("a file is at the folder path")}
			}
			if syscall.Access(path, writeAccess|searchAccess) != nil {
				return &FolderError{Path: path, Err: errors.New("folder is not writable")}
			}
			return nil
		}
		parent := Parent(path)
		if parent == path {
			return &FolderError{Path: path, Err: err}
		}
		path = parent
	}
}

func RequireNoFolderAt(path string) error {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return &FileError{Path: path, Reason: regularReason, Err: syscall.EISDIR}
	}
	return nil
}

func SyncFolder(dir string) error {
	folder, err := os.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err == nil {
		err = withCloseError(folder.Sync(), folder.Close())
	}
	if err != nil {
		return &FolderError{Path: dir, Err: err}
	}
	return nil
}
