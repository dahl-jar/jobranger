package airequeststests

import (
	"io"
	"net/http"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (send roundTrip) RoundTrip(request *http.Request) (*http.Response, error) { return send(request) }

func response(status int, header http.Header, body io.Reader) *http.Response {
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(body)}
}

func getRequest() airequests.Request {
	return airequests.Request{Method: http.MethodGet, URL: "https://example.invalid/"}
}

func zeroRandom() float64 { return 0 }
