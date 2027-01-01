package webrequeststests

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"testing"

	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	jobsHost  = "jobs.example.test"
	jobsURL   = "http://" + jobsHost + "/"
	noContent = "HTTP/1.1 204 No Content\r\n\r\n"
)

var publicAnswer = []netip.Addr{netip.MustParseAddr("8.8.8.8")}

func localTransport(t *testing.T, addresses []netip.Addr, open webrequests.OpenFunc) http.RoundTripper {
	t.Helper()
	return webrequests.GuardedTransport(func(_ context.Context, network, host string) ([]netip.Addr, error) {
		if network != "ip" || host != jobsHost {
			return nil, fmt.Errorf("unexpected lookup %s %s", network, host)
		}
		return addresses, nil
	}, open)
}

func pipePeer(t *testing.T, reply func(net.Conn)) net.Conn {
	t.Helper()
	client, peer := net.Pipe()
	var workers sync.WaitGroup
	workers.Go(func() { defer peer.Close(); reply(peer) })
	t.Cleanup(func() { client.Close(); peer.Close(); workers.Wait() })
	return client
}

func httpPeer(t *testing.T, host string, reply func(net.Conn)) net.Conn {
	t.Helper()
	var request *http.Request
	var err error
	t.Cleanup(func() {
		if err != nil || request == nil || request.Host != host || request.Proto != "HTTP/1.1" || request.Header.Get("Accept-Encoding") != "gzip" {
			t.Errorf("expected HTTP/1.1 gzip request to %s, got %v: %v", host, request, err)
		}
	})
	return pipePeer(t, func(peer net.Conn) {
		request, err = http.ReadRequest(bufio.NewReader(peer))
		if err == nil {
			defer request.Body.Close()
			reply(peer)
		}
	})
}

func pipeReply(t *testing.T, reply func(net.Conn)) http.RoundTripper {
	t.Helper()
	return localTransport(t, publicAnswer, func(context.Context, string, string) (net.Conn, error) { return httpPeer(t, jobsHost, reply), nil })
}

func compressed(t *testing.T, text string) []byte {
	t.Helper()
	var output bytes.Buffer
	writer := gzip.NewWriter(&output)
	_, err := writer.Write([]byte(text))
	requireAll(t, err)
	requireAll(t, writer.Close())
	return output.Bytes()
}

func wireRequest(t *testing.T, address string) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	requireAll(t, err)
	return request
}

func wireFailure(t *testing.T, transport http.RoundTripper, address string) error {
	t.Helper()
	response, err := transport.RoundTrip(wireRequest(t, address))
	if response != nil {
		response.Body.Close()
		t.Fatalf("unexpected response: %s", response.Status)
	}
	return err
}

func readReply(t *testing.T, transport http.RoundTripper) (body []byte, uncompressed bool, length int64) {
	t.Helper()
	response, err := transport.RoundTrip(wireRequest(t, jobsURL))
	requireAll(t, err)
	defer response.Body.Close()
	body, err = io.ReadAll(response.Body)
	requireAll(t, err)
	return body, response.Uncompressed, response.ContentLength
}
