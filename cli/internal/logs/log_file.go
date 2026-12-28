package logs

import (
	"os"
	"path/filepath"
	"syscall"
)

const (
	folderMode  = 0o700
	exposedBits = 0o077
	fileMode    = 0o600
	appendFlags = os.O_WRONLY | os.O_APPEND | os.O_CREATE | syscall.O_NOFOLLOW | syscall.O_NONBLOCK
)

func prepareFolder(dir string) error {
	if err := os.MkdirAll(dir, folderMode); err != nil {
		return err
	}
	folder, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer closeQuietly(folder)
	info, err := folder.Stat()
	if err != nil {
		return err
	}
	if info.Mode()&exposedBits != 0 {
		return folder.Chmod(folderMode)
	}
	return nil
}

func appendLine(dir, name string, line []byte) {
	if err := prepareFolder(dir); err != nil {
		return
	}
	file, err := os.OpenFile(filepath.Join(dir, name), appendFlags, fileMode)
	if err != nil {
		return
	}
	defer closeQuietly(file)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	if err := file.Chmod(fileMode); err != nil {
		return
	}
	_, _ = file.Write(line)
}

func closeQuietly(file *os.File) {
	_ = file.Close()
}
