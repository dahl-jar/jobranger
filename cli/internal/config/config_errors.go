package config

import "errors"

type Kind int

const (
	UnknownKey Kind = iota + 1
	Required
	NotBoolean
	NotNumber
	NotText
	NotList
	NotSection
	NotChoice
	AmountOutOfRange
	RunTimeFormat
	RunTimesTooClose
	NotOllamaURL
	NotSMTPURL
	NotAddress
	NotSender
	AddressMissing
	SMTPURLMissing
	AliasUsed
	DuplicateKey
	NotYAML
	NotUTF8
	Unreadable
	TooLong
	TooMany
	NotEvidenceID
	NotMonth
	BelowZero
	NotDocID
	ReservedID
	NotDate
	PictureSign
)

var kindNames = [...]string{
	UnknownKey:       "UnknownKey",
	Required:         "Required",
	NotBoolean:       "NotBoolean",
	NotNumber:        "NotNumber",
	NotText:          "NotText",
	NotList:          "NotList",
	NotSection:       "NotSection",
	NotChoice:        "NotChoice",
	AmountOutOfRange: "AmountOutOfRange",
	RunTimeFormat:    "RunTimeFormat",
	RunTimesTooClose: "RunTimesTooClose",
	NotOllamaURL:     "NotOllamaURL",
	NotSMTPURL:       "NotSMTPURL",
	NotAddress:       "NotAddress",
	NotSender:        "NotSender",
	AddressMissing:   "AddressMissing",
	SMTPURLMissing:   "SMTPURLMissing",
	AliasUsed:        "AliasUsed",
	DuplicateKey:     "DuplicateKey",
	NotYAML:          "NotYAML",
	NotUTF8:          "NotUTF8",
	Unreadable:       "Unreadable",
	TooLong:          "TooLong",
	TooMany:          "TooMany",
	NotEvidenceID:    "NotEvidenceID",
	NotMonth:         "NotMonth",
	BelowZero:        "BelowZero",
	NotDocID:         "NotDocID",
	ReservedID:       "ReservedID",
	NotDate:          "NotDate",
	PictureSign:      "PictureSign",
}

func (kind Kind) String() string {
	if kind < UnknownKey || int(kind) >= len(kindNames) {
		return "Unknown"
	}
	return kindNames[kind]
}

type Problem struct {
	Location string
	Kind     Kind
	Line     int
	Allowed  []string
	Limit    string
}

type InvalidError struct{ Problems []Problem }

func (failure *InvalidError) Error() string {
	return "invalid config"
}

var ErrMissing = errors.New("config missing")
