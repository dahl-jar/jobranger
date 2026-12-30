package logs

import (
	"os"
	"path/filepath"

	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

func appendLine(dir, name string, line []byte) {
	path := filepath.Join(dir, name)
	if err := privatefiles.CreateParent(path, nil); err != nil {
		return
	}
	file, err := privatefiles.OpenAppend(path, nil)
	if err != nil {
		return
	}
	defer closeQuietly(file)
	writeQuietly(file, line)
}

func writeQuietly(file *os.File, line []byte) {
	_, _ = file.Write(line)
}

func closeQuietly(file *os.File) {
	_ = file.Close()
}
