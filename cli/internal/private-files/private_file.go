package privatefiles

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

const (
	fileMode  = 0o600
	openFlags = syscall.O_NOFOLLOW | syscall.O_NONBLOCK
)

func CreateNew(path string) (created bool, err error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY|openFlags, fileMode)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, openError(path, err)
	}
	if err := withCloseError(file.Chmod(fileMode), file.Close()); err != nil {
		return false, openError(path, err)
	}
	return true, nil
}

func CheckIfPresent(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return openError(path, err)
	}
	return requireRegular(path, info.Mode())
}

func CheckExisting(path string, report Report) error {
	info, err := os.Lstat(path)
	if err != nil {
		return openError(path, err)
	}
	if err := requireRegular(path, info.Mode()); err != nil {
		return err
	}
	if info.Mode()&^fileMode == 0 {
		return nil
	}
	if err := os.Chmod(path, fileMode); err != nil {
		return openError(path, err)
	}
	if report != nil {
		report(Tightened{Name: filepath.Base(path)})
	}
	return nil
}

func Open(path string, report Report) (*os.File, error) {
	return openRegular(path, os.O_RDONLY, report)
}

func OpenAppend(path string, report Report) (*os.File, error) {
	return openRegular(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, report)
}

func openRegular(path string, flags int, report Report) (*os.File, error) {
	info, err := os.Lstat(path)
	if err == nil {
		if err := requireRegular(path, info.Mode()); err != nil {
			return nil, err
		}
	} else if flags&os.O_CREATE == 0 || !errors.Is(err, fs.ErrNotExist) {
		return nil, openError(path, err)
	}
	file, err := os.OpenFile(path, flags|openFlags, fileMode)
	if err != nil {
		return nil, openError(path, err)
	}
	info, err = file.Stat()
	if err != nil {
		err = openError(path, err)
	} else if err = requireRegular(path, info.Mode()); err == nil {
		err = tightenFile(file, info.Mode(), flags, report)
	}
	if err != nil {
		return nil, withCloseError(err, file.Close())
	}
	return file, nil
}

func tightenFile(file *os.File, mode fs.FileMode, flags int, report Report) error {
	exposed := mode&exposedBits != 0
	writable := flags&(os.O_WRONLY|os.O_RDWR) != 0
	if !exposed && (!writable || mode == fileMode) {
		return nil
	}
	if err := file.Chmod(fileMode); err != nil {
		return openError(file.Name(), err)
	}
	if exposed && report != nil {
		report(Tightened{Name: filepath.Base(file.Name())})
	}
	return nil
}
