package logs

type SourceCode string

const (
	HTTPStatus      SourceCode = "http_status"
	RequestRefused  SourceCode = "refused"
	BodyTooLarge    SourceCode = "too_large"
	RequestTimeout  SourceCode = "timeout"
	IncompleteBody  SourceCode = "incomplete"
	InvalidResponse SourceCode = "invalid_response"
	MissingResult   SourceCode = "missing_result"
	RequestFailed   SourceCode = "request_failed"
	SourcePanic     SourceCode = "panic"
)

type SourceFailure struct {
	Code   SourceCode `json:"failure,omitempty"`
	Status int        `json:"status,omitempty"`
	Reason string     `json:"reason,omitempty"`
}

const (
	sourceLogger = "commands.run"
	warningLevel = "warning"
	errorLevel   = "error"
)

type sourceEvent struct {
	entry
	Source  string `json:"source,omitempty"`
	AdID    string `json:"ad_id,omitempty"`
	Count   *int   `json:"count,omitempty"`
	Skipped *int   `json:"skipped,omitempty"`
	SourceFailure
}

func (writer *Writer) writeSource(record sourceEvent) {
	if writer == nil {
		return
	}
	record.Logger = sourceLogger
	writer.write(&record)
}

func (writer *Writer) SourceCrashed(source string, cause SourceFailure) {
	writer.writeSource(sourceEvent{
		Level: errorLevel, Event: "source.crashed",
		Source: source, SourceFailure: cause,
	})
}

func (writer *Writer) SourceDeadlinePassed(source string, count int) {
	writer.writeSource(sourceEvent{
		Level: warningLevel, Event: "source.deadline_passed",
		Source: source, Count: &count,
	})
}

func (writer *Writer) NavTokenFailed(cause SourceFailure) {
	writer.writeSource(sourceEvent{
		Level: errorLevel, Event: "nav.token.failed",
		SourceFailure: cause,
	})
}

func (writer *Writer) NavFeedFailed(cause SourceFailure) {
	writer.writeSource(sourceEvent{
		Level: errorLevel, Event: "nav.feed.failed",
		SourceFailure: cause,
	})
}

func (writer *Writer) NavItemsSkipped(skipped int) {
	writer.writeSource(sourceEvent{
		Level: warningLevel, Event: "nav.feed.skipped",
		Skipped: &skipped,
	})
}

func (writer *Writer) NavEntryFailed(adID string, cause SourceFailure) {
	writer.writeSource(sourceEvent{
		Level: warningLevel, Event: "nav.entry.failed",
		AdID: adID, SourceFailure: cause,
	})
}

func (writer *Writer) FinnRecentFailed(cause SourceFailure) {
	writer.writeSource(sourceEvent{
		Level: errorLevel, Event: "finn.recent.failed",
		SourceFailure: cause,
	})
}

func (writer *Writer) FinnSearchFailed(cause SourceFailure) {
	writer.writeSource(sourceEvent{
		Level: errorLevel, Event: "finn.search.failed",
		SourceFailure: cause,
	})
}

func (writer *Writer) FinnAdTextFailed(adID string, cause SourceFailure) {
	writer.writeSource(sourceEvent{
		Level: warningLevel, Event: "finn.ad_text.failed",
		AdID: adID, SourceFailure: cause,
	})
}

func (writer *Writer) LinkedInPostingFailed(adID string, cause SourceFailure) {
	writer.writeSource(sourceEvent{
		Level: warningLevel, Event: "linkedin.posting.failed",
		AdID: adID, SourceFailure: cause,
	})
}

func (writer *Writer) AshbyJobsSkipped(source string, skipped int) {
	writer.writeSource(sourceEvent{
		Level: warningLevel, Event: "ashby.job.skipped",
		Source: source, Skipped: &skipped,
	})
}

func (writer *Writer) TeamtailorItemsSkipped(source string, skipped int) {
	writer.writeSource(sourceEvent{
		Level: warningLevel, Event: "teamtailor.item.skipped",
		Source: source, Skipped: &skipped,
	})
}

func (writer *Writer) SourceFailed(source string, cause SourceFailure) {
	writer.writeSource(sourceEvent{
		Level: errorLevel, Event: "source.failed",
		Source: source, SourceFailure: cause,
	})
}

func (writer *Writer) PageAbandoned(source, adID string) {
	writer.writeSource(sourceEvent{
		Level: warningLevel, Event: "source.page.abandoned",
		Source: source, AdID: adID,
	})
}
