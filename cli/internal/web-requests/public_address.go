package webrequests

import (
	"context"
	"net/netip"
)

const ipv4Offset = 12

var nat64 = netip.MustParsePrefix("64:ff9b::/96")

var refusedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("fec0::/10"),
	netip.MustParsePrefix("ff00::/8"),
	netip.MustParsePrefix("100:0:0:1::/64"),
	netip.MustParsePrefix("5f00::/16"),
	netip.MustParsePrefix("::ffff:0:0:0/96"),
}

func publicAddress(address netip.Addr) bool {
	if !address.IsValid() || address.Zone() != "" {
		return false
	}

	address = address.Unmap()
	if nat64.Contains(address) {
		octets := address.As16()
		address = netip.AddrFrom4([4]byte(octets[ipv4Offset:]))
	}

	for _, network := range refusedNetworks {
		if network.Contains(address) {
			return false
		}
	}

	return true
}

func publicAddresses(
	ctx context.Context,
	host string,
	lookup LookupFunc,
) ([]netip.Addr, error) {
	addresses, err := resolveHost(ctx, host, lookup)
	if err != nil {
		return nil, err
	}

	if len(addresses) == 0 {
		return nil, refusedHost(host)
	}

	for _, address := range addresses {
		if !publicAddress(address) {
			return nil, refusedHost(host)
		}
	}

	return addresses, nil
}

func resolveHost(
	ctx context.Context,
	host string,
	lookup LookupFunc,
) ([]netip.Addr, error) {
	if address, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{address}, nil
	}

	return lookup(ctx, "ip", host)
}

func refusedHost(host string) *RefusedError {
	return &RefusedError{Reason: "private address host=" + host}
}
