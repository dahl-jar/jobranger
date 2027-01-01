package webrequests

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"time"
)

const (
	connectPhase   = "connect"
	connectTimeout = 30 * time.Second
	readTimeout    = 30 * time.Second
	maxHeaderBytes = 64 << 10
)

type LookupFunc func(context.Context, string, string) ([]netip.Addr, error)

type OpenFunc func(context.Context, string, string) (net.Conn, error)

type guardedDialer struct {
	lookup LookupFunc
	open   OpenFunc
}

type timedConnection struct {
	net.Conn
}

func SafeTransport() http.RoundTripper {
	dialer := &net.Dialer{}
	return GuardedTransport(net.DefaultResolver.LookupNetIP, dialer.DialContext)
}

func GuardedTransport(lookup LookupFunc, open OpenFunc) http.RoundTripper {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)

	dialer := guardedDialer{
		lookup: lookup,
		open:   open,
	}

	return &http.Transport{
		Proxy:                  nil,
		Protocols:              protocols,
		DialContext:            dialer.connect,
		DisableKeepAlives:      true,
		DisableCompression:     false,
		MaxResponseHeaderBytes: maxHeaderBytes,
		TLSHandshakeTimeout:    connectTimeout,
	}
}

func (dialer guardedDialer) connect(
	ctx context.Context,
	network string,
	endpoint string,
) (net.Conn, error) {
	host, port, err := net.SplitHostPort(endpoint)
	if err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	budget, cancel := context.WithTimeoutCause(
		ctx,
		connectTimeout,
		os.ErrDeadlineExceeded,
	)
	defer cancel()

	addresses, err := publicAddresses(budget, host, dialer.lookup)
	if stopped := connectionStop(ctx, budget, "dns lookup"); stopped != nil {
		return nil, stopped
	}
	if err != nil {
		return nil, err
	}

	return dialer.openAddresses(ctx, budget, network, port, addresses)
}

func (dialer guardedDialer) openAddresses(
	ctx context.Context,
	budget context.Context,
	network string,
	port string,
	addresses []netip.Addr,
) (net.Conn, error) {
	var lastFailure error
	for _, address := range addresses {
		if err := connectionStop(ctx, budget, connectPhase); err != nil {
			return nil, err
		}

		endpoint := net.JoinHostPort(address.String(), port)
		connection, err := dialer.open(budget, network, endpoint)
		if err != nil {
			lastFailure = err
			continue
		}

		if stopped := connectionStop(ctx, budget, connectPhase); stopped != nil {
			return nil, errors.Join(stopped, connection.Close())
		}

		return timedConnection{Conn: connection}, nil
	}

	if stopped := connectionStop(ctx, budget, connectPhase); stopped != nil {
		return nil, stopped
	}

	return nil, lastFailure
}

func connectionStop(
	ctx context.Context,
	budget context.Context,
	phase string,
) error {
	cause := context.Cause(budget)
	if err := ctx.Err(); err != nil {
		return err
	}

	if cause != nil {
		return fmt.Errorf("%s: %w", phase, cause)
	}

	return nil
}

func (connection timedConnection) Read(buffer []byte) (int, error) {
	deadline := time.Now().Add(readTimeout)
	if err := connection.SetReadDeadline(deadline); err != nil {
		return 0, err
	}

	return connection.Conn.Read(buffer)
}
