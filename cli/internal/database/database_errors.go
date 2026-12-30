package database

import (
	"errors"
	"fmt"
)

var ErrVersionNotNumber = errors.New("schema version is not a number")

type TooNewError struct{ Found, Supported int }

func (err *TooNewError) Error() string {
	return fmt.Sprintf("database schema %d is newer than this version supports (%d)", err.Found, err.Supported)
}

type UpgradeError struct {
	Step int
	Err  error
}

func (err *UpgradeError) Error() string {
	return fmt.Sprintf("upgrade %d failed and was rolled back: %v", err.Step, err.Err)
}

func (err *UpgradeError) Unwrap() error { return err.Err }

type CopyError struct {
	Path string
	Err  error
}

func (err *CopyError) Error() string {
	return fmt.Sprintf("safety copy failed path=%s: %v", err.Path, err.Err)
}

func (err *CopyError) Unwrap() error { return err.Err }
