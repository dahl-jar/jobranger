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
)

func (kind Kind) String() string {
	switch kind {
	case UnknownKey:
		return "UnknownKey"
	case Required:
		return "Required"
	case NotBoolean:
		return "NotBoolean"
	case NotNumber:
		return "NotNumber"
	case NotText:
		return "NotText"
	case NotList:
		return "NotList"
	case NotSection:
		return "NotSection"
	case NotChoice:
		return "NotChoice"
	case AmountOutOfRange:
		return "AmountOutOfRange"
	case RunTimeFormat:
		return "RunTimeFormat"
	case RunTimesTooClose:
		return "RunTimesTooClose"
	case NotOllamaURL:
		return "NotOllamaURL"
	case NotSMTPURL:
		return "NotSMTPURL"
	case NotAddress:
		return "NotAddress"
	case NotSender:
		return "NotSender"
	case AddressMissing:
		return "AddressMissing"
	case SMTPURLMissing:
		return "SMTPURLMissing"
	case AliasUsed:
		return "AliasUsed"
	case DuplicateKey:
		return "DuplicateKey"
	case NotYAML:
		return "NotYAML"
	case NotUTF8:
		return "NotUTF8"
	case Unreadable:
		return "Unreadable"
	}
	return "Unknown"
}

type Problem struct {
	Location string
	Kind     Kind
	Line     int
	Allowed  []string
}

type InvalidError struct{ Problems []Problem }

func (failure *InvalidError) Error() string {
	return "invalid config"
}

var ErrMissing = errors.New("config missing")
