package webrequeststests

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"syscall"
	"testing"

	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

type dialRecord struct{ endpoints []string }

func (record *dialRecord) refuse(_ context.Context, _ string, endpoint string) (net.Conn, error) {
	record.endpoints = append(record.endpoints, endpoint)
	return nil, syscall.ECONNREFUSED
}

func TestShouldRefusePrivateDestinations(t *testing.T) {
	t.Parallel()
	for host := range strings.FieldsSeq(`0.0.0.0 10.1.2.3 100.64.0.1 127.0.0.1 169.254.169.254 172.16.0.1 172.31.255.255
192.0.0.8 192.0.0.192 192.0.2.1 192.88.99.1 192.168.1.1 198.18.0.1 198.51.100.1 203.0.113.1 224.0.0.1
240.0.0.1 255.255.255.255 :: ::1 ::7f00:1 ::ffff:127.0.0.1 64:ff9b::7f00:1 64:ff9b:1::1 100::1 2001::1
2001:db8::1 2002::1 3fff::1 fc00::1 fd12::1 fe80::1%1 fec0::1 ff02::1 168.63.129.16 100:0:0:1::1
5f00::1 ::ffff:0:7f00:1 64:ff9b::a83f:8110`) {
		t.Run("should refuse "+host, func(t *testing.T) {
			t.Parallel()
			var record dialRecord
			address := "http://" + net.JoinHostPort(strings.ReplaceAll(host, "%", "%25"), "80")

			err := wireFailure(t, localTransport(t, nil, record.refuse), address)

			if refusal, ok := errors.AsType[*webrequests.RefusedError](err); !ok || refusal.Reason != "private address host="+host || len(record.endpoints) != 0 {
				t.Errorf("expected refusal for %s before dial, got %v, endpoints %v", host, err, record.endpoints)
			}
		})
	}
}

func TestShouldKeepPublicDestinations(t *testing.T) {
	t.Parallel()
	for host := range strings.FieldsSeq("8.8.8.8 2606:4700:4700::1111 ::ffff:1.1.1.1 64:ff9b::808:808 100.128.0.1 172.32.0.1 168.63.129.17") {
		t.Run("should dial "+host, func(t *testing.T) {
			t.Parallel()
			var record dialRecord
			endpoint := net.JoinHostPort(host, "80")

			err := wireFailure(t, localTransport(t, nil, record.refuse), "http://"+endpoint)

			if !errors.Is(err, syscall.ECONNREFUSED) || !slices.Equal(record.endpoints, []string{endpoint}) {
				t.Errorf("expected one refusal at %s, got %v: %v", endpoint, record.endpoints, err)
			}
		})
	}
}

func TestShouldRefuseWholeAnswer(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		addresses []netip.Addr
	}{
		{"empty", nil}, {"private last", []netip.Addr{publicAnswer[0], netip.IPv6Loopback()}}, {"private first", []netip.Addr{netip.MustParseAddr("10.0.0.1"), publicAnswer[0]}},
	} {
		t.Run("should refuse "+tc.name, func(t *testing.T) {
			t.Parallel()
			var record dialRecord

			err := wireFailure(t, localTransport(t, tc.addresses, record.refuse), jobsURL)

			if refusal, ok := errors.AsType[*webrequests.RefusedError](err); !ok || refusal.Reason != "private address host="+jobsHost || len(record.endpoints) != 0 {
				t.Errorf("expected host refusal, got %v, endpoints %v", err, record.endpoints)
			}
		})
	}
}

func TestShouldTryOnlyResolvedAddresses(t *testing.T) {
	t.Parallel()
	var record dialRecord
	lookups := 0
	transport := webrequests.GuardedTransport(func(context.Context, string, string) ([]netip.Addr, error) {
		lookups++
		if lookups > 1 {
			return []netip.Addr{netip.IPv6Loopback()}, nil
		}
		return []netip.Addr{netip.MustParseAddr("2606:4700:4700::1111"), publicAnswer[0]}, nil
	}, func(ctx context.Context, network, endpoint string) (net.Conn, error) {
		if len(record.endpoints) == 0 {
			return record.refuse(ctx, network, endpoint)
		}
		record.endpoints = append(record.endpoints, endpoint)
		return httpPeer(t, jobsHost+":8080", func(peer net.Conn) { io.WriteString(peer, noContent) }), nil
	})

	response, err := transport.RoundTrip(wireRequest(t, "http://jobs.example.test:8080/"))

	requireAll(t, err)
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent || lookups != 1 || !slices.Equal(record.endpoints, []string{"[2606:4700:4700::1111]:8080", "8.8.8.8:8080"}) {
		t.Errorf("status %d, lookups %d, endpoints %v", response.StatusCode, lookups, record.endpoints)
	}
}

func TestShouldKeepLookupFailure(t *testing.T) {
	t.Parallel()
	var record dialRecord
	failure := &net.DNSError{IsNotFound: true, Name: jobsHost}
	transport := webrequests.GuardedTransport(func(context.Context, string, string) ([]netip.Addr, error) { return nil, failure }, record.refuse)

	err := wireFailure(t, transport, jobsURL)

	if cause, ok := errors.AsType[*net.DNSError](err); !ok || cause != failure || len(record.endpoints) != 0 {
		t.Errorf("expected DNS failure before dial, got %v, endpoints %v", err, record.endpoints)
	}
}
