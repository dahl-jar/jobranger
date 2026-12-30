package privatefiles

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
)

const lockRetry = 50 * time.Millisecond

type Lock struct{ file *os.File }

var (
	ErrLocked      = errors.New("file is locked")
	ErrLockTimeout = errors.New("lock still held")
)

func TryLock(path string, report Report) (*Lock, error) {
	if err := CreateParent(path, report); err != nil {
		return nil, err
	}
	file, err := openRegular(path, os.O_RDWR|os.O_CREATE, report)
	if err != nil {
		return nil, err
	}
	err = takeLock(file)
	if err == nil {
		return &Lock{file: file}, nil
	}
	closeErr := file.Close()
	if errors.Is(err, ErrLocked) {
		if closeErr != nil {
			return nil, closeErr
		}
		return nil, ErrLocked
	}
	return nil, errors.Join(lockError(path, err), closeErr)
}

func takeLock(file *os.File) error {
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		runtime.KeepAlive(file)
		switch {
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EWOULDBLOCK):
			return ErrLocked
		default:
			return err
		}
	}
}

func lockError(path string, err error) error {
	number, ok := errors.AsType[syscall.Errno](err)
	if !ok {
		number = syscall.EIO
	}
	return &FileError{Path: path, Reason: fmt.Sprintf("lock failed errno=%d", number), Err: err}
}

func WaitForLock(ctx context.Context, path string, limit time.Duration, report Report) (*Lock, error) {
	start := time.Now()
	for {
		lock, err := TryLock(path, report)
		if !errors.Is(err, ErrLocked) {
			return lock, err
		}
		remaining := limit - time.Since(start)
		if remaining <= 0 {
			duration := strconv.FormatFloat(limit.Seconds(), 'f', -1, 64) + "s"
			return nil, fmt.Errorf("%w after %s file=%s", ErrLockTimeout, duration, filepath.Base(path))
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(min(lockRetry, remaining)):
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
}

func (lock *Lock) Release() error {
	file := lock.file
	if file == nil {
		return nil
	}
	lock.file = nil
	return file.Close()
}
