package ads

import (
	"database/sql"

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

func readAd(rows *sql.Rows) (Ad, error) {
	var ad Ad
	var technologies, requirements sql.NullString
	var requiresMaster, republished int64
	var programming *int64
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
	ad.RequiresMaster = requiresMaster != 0
	ad.Republished = republished != 0
	if programming != nil {
		ad.IsProgrammingJob = new(*programming != 0)
	}
	return ad, nil
}
