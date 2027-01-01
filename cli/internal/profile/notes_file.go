package profile

import (
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

const (
	aboutKey   = "about"
	docsKey    = "docs"
	textKey    = "text"
	addedAtKey = "added_at"
)

type Notes struct {
	About     string
	Documents []Document
}

type Document struct{ ID, Name, Text, AddedAt string }

var documentID = regexp.MustCompile("^" + documentPrefix + "[a-z0-9_]{1,36}$")

func LoadNotes(path string) (Notes, error) {
	root, err := config.OpenFile(path, aboutKey, docsKey)
	if errors.Is(err, config.ErrMissing) {
		return Notes{}, nil
	}
	if err != nil {
		return Notes{}, err
	}
	var notes Notes
	if about := root.Text(aboutKey); about != nil {
		notes.About = *about
	}
	items := root.Sections(docsKey, idKey, nameKey, textKey, addedAtKey)
	for _, item := range items {
		notes.Documents = append(notes.Documents, readDocument(item))
	}
	if err := root.Err(); err != nil {
		return Notes{}, err
	}
	notes.validate(root, items, filepath.Base(path))
	if err := root.Err(); err != nil {
		return Notes{}, err
	}
	return notes, nil
}

func readDocument(item *config.Section) Document {
	return Document{
		ID:      item.RequiredText(idKey),
		Name:    item.RequiredText(nameKey),
		Text:    item.RequiredContent(textKey),
		AddedAt: item.RequiredText(addedAtKey),
	}
}

func (notes Notes) validate(root *config.Section, items []*config.Section, fileName string) {
	total := fieldLength(root, aboutKey, notes.About, aboutLimit)
	if len(notes.Documents) > documentLimit {
		root.Fail(docsKey, config.TooMany, strconv.Itoa(documentLimit))
	}
	seen := make(map[string]bool)
	for i, document := range notes.Documents {
		total += document.validate(items[i], seen)
	}
	if total > notesLimit {
		root.Fail(fileName, config.TooLong, strconv.Itoa(notesLimit))
	}
}

func (document Document) validate(item *config.Section, seen map[string]bool) int {
	switch {
	case !documentID.MatchString(document.ID):
		item.Fail(idKey, config.NotDocID)
	case seen[document.ID]:
		item.Fail(idKey, config.DuplicateKey)
	default:
		seen[document.ID] = true
	}
	fieldLength(item, nameKey, document.Name, nameLimit)
	length := fieldLength(item, textKey, document.Text, documentTextLimit)
	if date, err := time.Parse(time.DateOnly, document.AddedAt); err != nil || date.Year() == 0 {
		item.Fail(addedAtKey, config.NotDate)
	}
	return length
}
