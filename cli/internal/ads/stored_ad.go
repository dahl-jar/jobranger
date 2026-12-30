package ads

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

type Ad struct {
	ID                string
	Source            string
	SourceID          string
	Title             string
	Company           string
	Location          string
	Published         *string
	Deadline          *string
	URL               string
	Description       *string
	Label             *string
	Summary           *string
	RequiresMaster    bool
	IsProgrammingJob  *bool
	DisplayTitle      *string
	RoleType          *string
	Technologies      []string
	Requirements      []string
	Assessment        *string
	ApplyURL          *string
	ApplyStatus       *string
	ApplyCheckedAt    *string
	Republished       bool
	FirstSeen         *string
	ClosedAt          *string
	FirstClassifiedAt *string
	AssessmentVersion *string
}

type Classification struct {
	Label            string
	Summary          *string
	DisplayTitle     *string
	RoleType         *string
	Assessment       *string
	RequiresMaster   bool
	IsProgrammingJob bool
	Technologies     []string
	Requirements     []string
}

type storedFlag bool

func (flag *storedFlag) Scan(value any) error {
	switch number := value.(type) {
	case int64:
		*flag = number != 0
	case float64:
		*flag = number <= -1 || number >= 1
	case string:
		*flag = textFlag(number)
	case []byte:
		*flag = textFlag(string(number))
	default:
		return fmt.Errorf("cannot read ad flag from %T", value)
	}
	return nil
}

func textFlag(value string) storedFlag {
	digits := strings.TrimLeft(value, " \t\n\v\f\r")
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		digits = digits[1:]
	}
	digits = strings.TrimLeft(digits, "0")
	return len(digits) > 0 && digits[0] >= '1' && digits[0] <= '9'
}

func readAd(rows *sql.Rows) (Ad, error) {
	var ad Ad
	var technologies, requirements sql.NullString
	var requiresMaster, republished storedFlag
	var programming *storedFlag
	err := rows.Scan(
		&ad.ID,
		&ad.Source,
		&ad.SourceID,
		&ad.Title,
		&ad.Company,
		&ad.Location,
		&ad.Published,
		&ad.Deadline,
		&ad.URL,
		&ad.Description,
		&ad.Label,
		&ad.Summary,
		&requiresMaster,
		&programming,
		&ad.DisplayTitle,
		&ad.RoleType,
		&technologies,
		&requirements,
		&ad.Assessment,
		&ad.ApplyURL,
		&ad.ApplyStatus,
		&ad.ApplyCheckedAt,
		&republished,
		&ad.FirstSeen,
		&ad.ClosedAt,
		&ad.FirstClassifiedAt,
		&ad.AssessmentVersion,
	)
	if err != nil {
		return Ad{}, err
	}
	ad.Technologies = database.ParseList(technologies)
	ad.Requirements = database.ParseList(requirements)
	ad.RequiresMaster = bool(requiresMaster)
	ad.Republished = bool(republished)
	ad.IsProgrammingJob = (*bool)(programming)
	return ad, nil
}
