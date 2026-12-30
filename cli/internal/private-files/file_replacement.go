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
	tempSuffix = ".tmp"
	linkLimit  = 40
)

func Write(path string, content []byte, report Report) error {
	if err := CreateParent(path, report); err != nil {
		return err
	}
	return replace(path, content)
}

func WriteThroughLink(path string, content []byte, report Report) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && info.Mode()&fs.ModeSymlink == 0 {
		return Write(path, content, report)
	}
	if err != nil {
		return err
	}
	target, err := linkTarget(path)
	if err != nil {
		return err
	}
	return replace(target, content)
}

func linkTarget(path string) (string, error) {
	current := path
	for depth := 0; ; depth++ {
		info, err := os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return current, nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			return current, nil
		}
		if depth >= linkLimit {
			return "", &FileError{Path: path, Reason: linkReason, Err: syscall.ELOOP}
		}
		current, err = nextLink(path, current)
		if err != nil {
			return "", err
		}
	}
}

func nextLink(path, current string) (string, error) {
	target, err := os.Readlink(current)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(target) {
		parent, _ := filepath.Split(current)
		target = parent + target
	}
	parent, name := filepath.Split(target)
	if name == "" || name == "." || name == ".." {
		return "", &FileError{Path: path, Reason: regularReason, Err: syscall.EISDIR}
	}
	if parent == "" {
		parent = "."
	}
	resolved, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolved, name), nil
}

func replace(path string, content []byte) error {
	dir := filepath.Dir(path)
	file, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*"+tempSuffix)
	if err != nil {
		return err
	}
	if err = writeTemp(file, content); err == nil {
		err = os.Rename(file.Name(), path)
	}
	if err != nil {
		if cleanupErr := unlinkTemp(file.Name()); cleanupErr != nil {
			return errors.Join(err, cleanupErr)
		}
		return err
	}
	return SyncFolder(dir)
}

func writeTemp(file *os.File, content []byte) error {
	err := file.Chmod(fileMode)
	if err == nil {
		_, err = file.Write(content)
	}
	if err == nil {
		err = file.Sync()
	}
	return withCloseError(err, file.Close())
}

func RemoveLeftovers(path string) error {
	dir := filepath.Dir(path)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	prefix := "." + filepath.Base(path) + "."
	for _, entry := range entries {
		rest, matched := strings.CutPrefix(entry.Name(), prefix)
		if !matched || entry.IsDir() || !strings.HasSuffix(rest, tempSuffix) {
			continue
		}
		if err := unlinkTemp(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func unlinkTemp(path string) error {
	if err := syscall.Unlink(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return &os.PathError{Op: "unlink", Path: path, Err: err}
	}
	return nil
}
