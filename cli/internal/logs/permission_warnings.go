package logs

import (
	"unicode/utf16"

	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

const (
	permissionLogger = "logs.permissionsTightened"
	maxNameUnits     = 64
)

type fileWarning struct {
	entry
	File string `json:"file"`
}

type folderWarning struct {
	entry
	Dir string `json:"dir"`
}

func (writer *Writer) PermissionsTightened(change privatefiles.Tightened) {
	name := shortName(change.Name)
	if change.Folder {
		writer.write(&folderWarning{
			Level: "warning", Logger: permissionLogger, Event: "paths.private_dir.tightened",
			Dir: name,
		})
		return
	}
	writer.write(&fileWarning{
		Level: "warning", Logger: permissionLogger, Event: "paths.private_file.tightened",
		File: name,
	})
}

func shortName(name string) string {
	units := utf16.Encode([]rune(name))
	return string(utf16.Decode(units[:min(len(units), maxNameUnits)]))
}
