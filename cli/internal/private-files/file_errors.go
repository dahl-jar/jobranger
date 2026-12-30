package privatefiles

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

const (
	linkReason    = "symbolic link"
	regularReason = "not a regular file"
)

type (
	FileError struct {
		Path, Reason string
		Err          error
	}
	FolderError struct {
		Path   string
		IsFile bool
		Err    error
	}
)

func (failure *FileError) Error() string {
	return fmt.Sprintf("file cannot be used path=%s reason=%s", failure.Path, failure.Reason)
}

func (failure *FileError) Unwrap() error { return failure.Err }

func (failure *FolderError) Error() string {
	return fmt.Sprintf("folder cannot be used path=%s reason=%v", failure.Path, failure.Err)
}

func (failure *FolderError) Unwrap() error { return failure.Err }

func openError(path string, err error) error {
	failure := &FileError{Path: path, Err: err}
	number, _ := errors.AsType[syscall.Errno](err)
	switch {
	case errors.Is(err, syscall.ELOOP):
		failure.Reason = linkReason
	case errors.Is(err, syscall.EISDIR):
		failure.Reason = regularReason
	case errors.Is(err, syscall.ENXIO):
		if info, lookupErr := os.Lstat(path); lookupErr == nil && info.Mode()&fs.ModeNamedPipe != 0 {
			failure.Reason = regularReason
		}
	}
	if failure.Reason == "" {
		failure.Reason = fmt.Sprintf("open failed errno=%d", number)
	}
	return failure
}

func requireRegular(path string, mode fs.FileMode) error {
	if mode.IsRegular() {
		return nil
	}
	if mode&fs.ModeSymlink != 0 {
		return &FileError{Path: path, Reason: linkReason, Err: syscall.ELOOP}
	}
	return &FileError{Path: path, Reason: regularReason, Err: fs.ErrInvalid}
}

func withCloseError(err, closeErr error) error {
	if err == nil {
		return closeErr
	}
	if closeErr == nil {
		return err
	}
	return errors.Join(err, closeErr)
}
