package database

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/mattn/go-sqlite3"

	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

const (
	copySuffix      = ".before-upgrade"
	temporarySuffix = ".tmp"
	deleteJournal   = "PRAGMA journal_mode=DELETE"
)

var sideFiles = [...]string{"-journal", "-wal", "-shm"}

func saveCopy(ctx context.Context, path string) error {
	target := path + copySuffix
	temporary := target + temporarySuffix
	if err := clearTemporary(temporary); err != nil {
		return &CopyError{Path: target, Err: err}
	}
	created, err := privatefiles.CreateNew(temporary)
	if !created && err == nil {
		err = &fs.PathError{Op: "create", Path: temporary, Err: fs.ErrExist}
	}
	if err == nil {
		err = copyPages(ctx, path, temporary)
	}
	var renamed bool
	if err == nil {
		renamed, err = publishCopy(temporary, target)
	}
	if err == nil {
		return nil
	}
	if created && !renamed {
		err = errors.Join(err, clearTemporary(temporary))
	}
	return &CopyError{Path: target, Err: err}
}

func regularCopy(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("not a regular file: %s", path)
	}
	return true, nil
}

func clearTemporary(temporary string) error {
	paths := []string{temporary}
	for _, suffix := range sideFiles {
		paths = append(paths, temporary+suffix)
	}
	var files []string
	for _, path := range paths {
		exists, err := regularCopy(path)
		if err != nil {
			return err
		}
		if exists {
			files = append(files, path)
		}
	}
	var failures error
	for _, file := range files {
		failures = errors.Join(failures, os.Remove(file))
	}
	return failures
}

func copyPages(ctx context.Context, source, target string) (err error) {
	live, err := connect(ctx, source)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, live.Close()) }()
	saved, err := connect(ctx, target)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, saved.Close()) }()
	reader, err := live.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, reader.Close()) }()
	writer, err := saved.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, writer.Close()) }()

	err = reader.Raw(func(sourceDriver any) error {
		return writer.Raw(func(targetDriver any) error {
			sourceConn, ok := sourceDriver.(*sqlite3.SQLiteConn)
			if !ok {
				return fmt.Errorf("unexpected source driver %T", sourceDriver)
			}
			targetConn, ok := targetDriver.(*sqlite3.SQLiteConn)
			if !ok {
				return fmt.Errorf("unexpected target driver %T", targetDriver)
			}
			return backup(sourceConn, targetConn)
		})
	})
	if err != nil {
		return err
	}
	var mode string
	if err := writer.QueryRowContext(ctx, deleteJournal).Scan(&mode); err != nil {
		return err
	}
	if mode != "delete" {
		return fmt.Errorf("unexpected safety copy journal mode: %s", mode)
	}
	return nil
}

func backup(source, target *sqlite3.SQLiteConn) error {
	snapshot, err := target.Backup("main", source, "main")
	if err != nil {
		return err
	}
	const allPages = -1
	done, err := snapshot.Step(allPages)
	if !done && err == nil {
		err = errors.New("database backup incomplete")
	}
	return errors.Join(err, snapshot.Finish())
}

func refuseSideFiles(path string) error {
	for _, suffix := range sideFiles {
		sibling := path + suffix
		if _, err := os.Lstat(sibling); err == nil {
			return fmt.Errorf("unexpected database file: %s", sibling)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func publishCopy(temporary, target string) (renamed bool, err error) {
	if err := refuseSideFiles(temporary); err != nil {
		return false, err
	}
	file, err := privatefiles.Open(temporary, nil)
	if err != nil {
		return false, err
	}
	if err := errors.Join(file.Sync(), file.Close()); err != nil {
		return false, err
	}
	if _, err := regularCopy(target); err != nil {
		return false, err
	}
	if err := refuseSideFiles(target); err != nil {
		return false, err
	}
	if err := os.Rename(temporary, target); err != nil {
		return false, err
	}
	return true, privatefiles.SyncFolder(filepath.Dir(target))
}
