package relaylinktests

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	relaylink "github.com/dahl-jar/jobranger/cli/internal/relay-link"
)

func relayKey() string {
	var key [32]byte
	rand.Read(key[:])
	return base64.StdEncoding.EncodeToString(key[:])
}

func startRelay(t *testing.T) string {
	t.Helper()
	dll, err := filepath.Abs("../../../../dotnet/relay/src/Jobranger.Relay/bin/Release/net10.0/Jobranger.Relay.dll")
	requireSuccess(t, err)
	if _, err = os.Stat(dll); err != nil {
		if errors.Is(err, fs.ErrNotExist) && os.Getenv("JOBRANGER_RELAY_REQUIRED") != "1" {
			t.Skip("release relay not built")
		}
		t.Fatal(err)
	}
	home, err := os.UserHomeDir()
	requireSuccess(t, err)
	runtime := filepath.Join(home, ".dotnet", "dotnet")
	if _, err = os.Stat(runtime); errors.Is(err, fs.ErrNotExist) {
		runtime = "dotnet"
	} else if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	command := exec.CommandContext(ctx, runtime, dll)
	command.Dir = filepath.Dir(dll)
	var config net.ListenConfig
	listener, err := config.Listen(ctx, "tcp", "127.0.0.1:0")
	requireSuccess(t, err)
	address := "http://" + listener.Addr().String()
	command.Env = append(os.Environ(), "HOME="+t.TempDir(), "Relay__HandleKey="+relayKey(), "Relay__RedactionKey="+relayKey(), "Relay__KnownProxyNetworks__0=10.42.0.0/16", "Relay__SiteOrigin="+siteOrigin, "ASPNETCORE_URLS="+address)
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	if err = command.Start(); err != nil {
		t.Fatal("could not start local relay")
	}
	exited := make(chan struct{})
	go func() { command.Wait(); close(exited) }()
	t.Cleanup(func() { cancel(); <-exited })
	awaitRelay(t, address, exited)
	return address
}

func awaitRelay(t *testing.T, address string, exited <-chan struct{}) {
	t.Helper()
	attempt, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-exited:
			t.Fatal("relay exited before health check")
		case <-attempt.Done():
			t.Fatal("relay did not become healthy")
		case <-ticker.C:
			request, err := http.NewRequestWithContext(attempt, http.MethodGet, address+"/healthz", nil)
			requireSuccess(t, err)
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				continue
			}
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
	}
}

func postPair(t *testing.T, endpoint string, fields map[string]any) map[string]string {
	t.Helper()
	fields["v"] = 1
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatal("invalid pairing request")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		t.Fatal("invalid pairing endpoint")
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal("pairing request failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("pairing status %d", response.StatusCode)
	}
	var reply map[string]json.RawMessage
	if json.NewDecoder(response.Body).Decode(&reply) != nil {
		t.Fatal("invalid pairing response")
	}
	return pairingFields(t, request.URL.Path, reply)
}

func pairingFields(t *testing.T, path string, reply map[string]json.RawMessage) map[string]string {
	t.Helper()
	keys := []string{"channel", "handle"}
	switch path {
	case "/pair/nonce":
		keys = []string{"nonce"}
	case "/pair/start":
		keys = append(keys, "code")
	}
	result := make(map[string]string)
	for _, key := range keys {
		var value string
		if json.Unmarshal(reply[key], &value) != nil || value == "" {
			t.Fatalf("missing pairing field %s", key)
		}
		result[key] = value
	}
	return result
}

func pairHandles(t *testing.T, address string) (channel, cli, browser string) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal("pairing key generation failed")
	}
	encode := base64.RawURLEncoding.EncodeToString
	digest := sha256.Sum256(append([]byte("jobranger-chan"), public...))
	channel = encode(digest[:])
	nonce := postPair(t, address+"/pair/nonce", map[string]any{"channel": channel})["nonce"]
	signature := ed25519.Sign(private, []byte("jobranger relay v1\npair.start\n"+nonce))
	start := postPair(t, address+"/pair/start", map[string]any{"publicKey": encode(public), "nonce": nonce, "signature": encode(signature)})
	claim := postPair(t, address+"/pair/claim", map[string]any{"code": start["code"]})
	if start["channel"] != channel || claim["channel"] != channel {
		t.Fatal("paired channels differ")
	}
	return channel, start["handle"], claim["handle"]
}

func localConnection(t *testing.T, address, handle string) *relaylink.Connection {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	t.Cleanup(cancel)
	connection, err := relaylink.Open(ctx, address, handle)
	if err != nil {
		t.Fatal("local relay open failed")
	}
	t.Cleanup(func() { connection.Close() })
	return connection
}

func localDelivery(t *testing.T, sender, receiver *relaylink.Connection, envelope string) {
	t.Helper()
	if err := sender.Send(t.Context(), []byte(envelope)); err != nil {
		t.Fatal("local send failed")
	}
	received := trafficEvent(t, receiver, relaylink.Received)

	var got, want map[string]any
	if json.Unmarshal(received.Envelope, &got) != nil || json.Unmarshal([]byte(envelope), &want) != nil || !maps.Equal(got, want) {
		t.Fatal("relay changed envelope fields")
	}
}

func TestShouldExchangeThroughLocalRelay(t *testing.T) {
	address := startRelay(t)
	for _, scenario := range []string{"exchange messages both ways", "report the closed session", "disconnect the replaced CLI"} {
		t.Run("should "+scenario, func(t *testing.T) {
			channel, cliHandle, browserHandle := pairHandles(t, address)
			installOpeningTransport(t, browserTransport{next: http.DefaultTransport, handle: browserHandle})
			cli := localConnection(t, address, cliHandle)

			if scenario == "disconnect the replaced CLI" {
				localConnection(t, address, cliHandle)

				trafficEvent(t, cli, relaylink.Replaced)
				event := trafficEvent(t, cli, relaylink.Disconnected)
				wantTrafficError(t, event.Err, "relay disconnected")
				if _, ok := <-cli.Events(); ok {
					t.Fatal("event after replacement disconnect")
				}
				return
			}

			browser := localConnection(t, address, browserHandle)
			hello := strings.ReplaceAll(`{"v":1,"channel":"<channel>","sid":"AAECAwQFBgcICQoLDA0ODw","seq":0,"kind":"hello","ciphertext":"eyJ0IjoiYWJvcnQifQ"}`, "<channel>", channel)
			data := strings.ReplaceAll(`{"v":1,"channel":"<channel>","sid":"AAECAwQFBgcICQoLDA0ODw","seq":1,"kind":"data","ciphertext":"AAAAAAAAAAAAAAAAAAAAAA"}`, "<channel>", channel)

			localDelivery(t, browser, cli, hello)
			if scenario == "exchange messages both ways" {
				localDelivery(t, cli, browser, data)
				return
			}

			if err := browser.Close(); err != nil {
				t.Fatal("browser close failed")
			}

			event := trafficEvent(t, cli, relaylink.SessionsClosed)
			if !slices.Equal(event.SessionIDs, []string{pairedID}) {
				t.Fatal("wrong closed session")
			}

			if err := cli.Send(t.Context(), []byte(data)); err != nil {
				t.Fatal("send after browser close failed")
			}
		})
	}
}
