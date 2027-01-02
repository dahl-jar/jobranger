package aiservicestests

import (
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
	"testing"

	aiservices "github.com/dahl-jar/jobranger/cli/internal/ai-services"
)

func TestShouldUseOllamaCredentials(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ raw, decoded string }{
		{"u:a b", "u:a b"},
		{"u:a^b", "u:a^b"},
		{"u:a{b", "u:a{b"},
		{"u:a}b", "u:a}b"},
		{"u:a\"b", "u:a\"b"},
		{"u:a<b", "u:a<b"},
		{"u:a>b", "u:a>b"},
		{"u:a[b", "u:a[b"},
		{"u:a]b", "u:a]b"},
		{"u:a`b", "u:a`b"},
		{"u:a|b", "u:a|b"},
		{"u:aæb", "u:aæb"},
		{"user:pass", "user:pass"},
		{"u%40:p%3A%C3%B8", "u@:p:ø"},
		{"user", "user:"},
	} {
		t.Run("should decode "+tc.raw, func(t *testing.T) {
			t.Parallel()
			setup := uncheckedSetup(t, aiservices.Ollama)
			setup.Settings.OllamaURL = "http://" + tc.raw + "@127.0.0.1:11434/v1//v1/"
			var urls []string
			setup.Transport = func(proxy bool) http.RoundTripper {
				if proxy {
					t.Error("used proxy")
				}
				return setupTransport(func(request *http.Request) (*http.Response, error) {
					urls = append(urls, request.URL.String())
					if request.URL.User != nil || request.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte(tc.decoded)) {
						t.Error("wrong Basic credentials or URL user")
					}
					if request.Method == http.MethodGet {
						return serviceResponse(401, ""), nil
					}
					return serviceResponse(200, ollamaAnswer), nil
				})
			}
			client := serviceClient(t, setup)
			prompt := ollamaPrompt()

			answer, err := client.Classify(t.Context(), prompt)
			key, keyErr := client.TestKey(t.Context())

			if err != nil || answer != (aiservices.Reply{Text: "A", Stop: aiservices.Done}) {
				t.Errorf("Classify = %+v, %v", answer, err)
			}
			if keyErr != nil || key.OK || key.Message != "Ollama at "+localOrigin+" refused the request (HTTP 401). Check its access settings" {
				t.Errorf("TestKey = %+v, %v", key, keyErr)
			}
			if !slices.Equal(urls, []string{localOrigin + "/api/show", localOrigin + "/api/chat", localOrigin + "/api/tags"}) {
				t.Errorf("requests = %v", urls)
			}
		})
	}
}

func TestShouldHideInvalidOllamaCredentials(t *testing.T) {
	t.Parallel()
	const want = "ollama_url is not an http or https URL with a host, or has an unescaped @ outside the login"
	for _, tc := range []struct{ condition, raw, forbidden string }{
		{"slash before at sign", "http://sEcReT/@127.0.0.1:11434", "sEcReT"},
		{"second at sign after slash", "http://user:p@sEcReT/x@127.0.0.1:11434", "user sEcReT"},
		{"path after port", "http://user:12/sEcReT@127.0.0.1:11434", "user 12 sEcReT"},
		{"fragment after port", "http://user:12#sEcReT@127.0.0.1:11434", "user 12 sEcReT"},
		{"query after port", "http://user:12?sEcReT@127.0.0.1:11434", "user 12 sEcReT"},
		{"at sign after empty port", "http://user:/sEcReT@127.0.0.1:11434", "user sEcReT"},
		{"path without port", "http://tok/sEcReT@127.0.0.1:11434", "tok sEcReT"},
		{"slash after colon value", "http://user:sEcReT/@box", "user sEcReT"},
		{"at sign in path", "https://box/@team", "box team"},
		{"at sign in query", "http://user:pass@box/?email=a@b", "user pass email"},
		{"embedded newline", "http://user:pa\nss@box", "user pa ss"},
		{"incomplete IPv6 host", "http://user:pass@[::1", "user pass"},
		{"unsupported scheme", "ftp://user:p@ss@box", "user p@ss"},
		{"single slash scheme", "http:/user:pass@box", "user pass"},
		{"missing scheme", "user:pass@box", "user pass"},
		{"bare host and port", "localhost:11434", "localhost 11434"},
		{"slash in schemeless login", "admin:/sEcReT@127.0.0.1:11434", "admin sEcReT"},
		{"encoded at sign", "http://user:sEcReT%40127.0.0.1:43215", "user sEcReT"},
	} {
		t.Run("should hide credentials for "+tc.condition, func(t *testing.T) {
			t.Parallel()
			setup := uncheckedSetup(t, aiservices.Ollama)
			setup.Settings.OllamaURL = tc.raw

			client, err := aiservices.New(setup)

			checkRefusedSetup(t, client, err, want)
			for part := range strings.FieldsSeq(tc.forbidden) {
				if err != nil && strings.Contains(err.Error(), part) {
					t.Error("refusal exposed part of the address")
				}
			}
		})
	}
}

func TestShouldKeepOllamaPath(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ raw, root string }{
		{"https://box/p/V1/v1/?q=x#f", "https://box/p/V1?q=x#f"},
		{"https://box/%40team", "https://box/%40team"},
		{"https://box/a%20b/v1", "https://box/a%20b"},
	} {
		t.Run("should preserve "+tc.root, func(t *testing.T) {
			t.Parallel()
			setup := serviceSetup(aiservices.Ollama, "a", func(request *http.Request) (*http.Response, error) {
				if request.URL.String() != tc.root+"/api/tags" || request.Method != http.MethodGet || request.ContentLength != 0 {
					t.Errorf("tags = %s %s length %d", request.Method, request.URL, request.ContentLength)
				}
				if request.URL.Scheme == "https" && request.Header.Values("Authorization") != nil {
					t.Error("unexpected authorization")
				}
				return serviceResponse(404, ""), nil
			})
			setup.Settings.OllamaURL = tc.raw
			client := serviceClient(t, setup)

			key, err := client.TestKey(t.Context())

			if err != nil || key.OK || key.Message != "Ollama at "+tc.root+" answered HTTP 404. Check ollama_url" {
				t.Errorf("TestKey = %+v, %v", key, err)
			}
		})
	}
}
