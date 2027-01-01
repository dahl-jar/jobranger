package jobsources

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

const (
	feedDepth                          = 32
	feedMalformed      invalidResponse = "teamtailor returned malformed XML"
	feedTooDeep        invalidResponse = "teamtailor feed nests deeper than 32 levels"
	feedMissingChannel invalidResponse = "teamtailor feed has no RSS channel"
)

type feedNode struct {
	XMLName xml.Name
	Nodes   []feedNode `xml:",any"`
	Text    string     `xml:",chardata"`
}

func feedDecoder(body []byte, converted bool) *xml.Decoder {
	decoder := xml.NewDecoder(bytes.NewReader(body))
	var encodingSeen bool
	decoder.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		if encodingSeen || !strings.EqualFold(label, "ISO-8859-1") {
			return nil, feedMalformed
		}
		encodingSeen = true
		if converted {
			return input, nil
		}
		return charmap.ISO8859_1.NewDecoder().Reader(input), nil
	}
	return decoder
}

func feedChannel(body []byte) (feedNode, error) {
	body = bytes.TrimPrefix(body, []byte("\ufeff"))
	converted := !utf8.Valid(body)
	if converted {
		var err error
		body, err = charmap.ISO8859_1.NewDecoder().Bytes(body)
		if err != nil {
			return feedNode{}, feedMalformed
		}
	}
	if err := scanFeed(feedDecoder(body, converted)); err != nil {
		return feedNode{}, err
	}
	var root feedNode
	if err := feedDecoder(body, converted).Decode(&root); err != nil {
		return feedNode{}, feedMalformed
	}
	if root.XMLName.Local == "rss" {
		for _, child := range root.Nodes {
			if child.XMLName.Local == "channel" {
				return child, nil
			}
		}
	}
	return feedNode{}, feedMissingChannel
}

func scanFeed(decoder *xml.Decoder) error {
	depth := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return feedMalformed
		}
		if _, ok := token.(xml.EndElement); ok {
			depth--
		}
		if depth > feedDepth {
			return feedTooDeep
		}
		if _, ok := token.(xml.StartElement); ok {
			depth++
		}
	}
}

func (node feedNode) childText(name string) string {
	for _, child := range node.Nodes {
		if child.XMLName.Local == name && child.Text != "" {
			return strings.TrimSpace(child.Text)
		}
	}
	return ""
}

func (node feedNode) locations(places []string) []string {
	for _, child := range node.Nodes {
		if child.XMLName.Local == "location" && inNorway(child.childText("country")) {
			if place := cmp.Or(child.childText("city"), child.childText("name")); place != "" {
				places = append(places, place)
			}
		}
		places = child.locations(places)
	}
	return places
}
