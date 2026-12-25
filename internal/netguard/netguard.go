// Package netguard stops user-supplied hosts (FTP/SFTP servers) from reaching
// the platform's own network: loopback, private, link-local (cloud metadata)
// and other non-public addresses. It runs at dial time, after DNS, so a name
// that later resolves to a private address is refused too.
package netguard

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrPrivate is returned when a dial targets a non-public address.
var ErrPrivate = errors.New("this server address is on a private network and is not allowed")

// Public reports whether ip is a globally routable unicast address.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	for _, p := range blocked {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

var blocked = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), // NAT64 can map to private IPv4
}

// Control is a net.Dialer.Control that refuses non-public addresses, or nil
// (no check) when allowPrivate is set.
func Control(allowPrivate bool) func(network, address string, c syscall.RawConn) error {
	if allowPrivate {
		return nil
	}
	return func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return fmt.Errorf("netguard: %w", err)
		}
		if !Public(ap.Addr()) {
			return fmt.Errorf("%w (%s)", ErrPrivate, ap.Addr())
		}
		return nil
	}
}

// HTTPClient returns a client that reaches public addresses only, for URLs a
// customer's credentials name. It ignores proxies so the check sees the real
// address.
func HTTPClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.DialContext = Dialer(false, net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	return &http.Client{Transport: t}
}

// Dialer returns a dialer with Control set.
func Dialer(allowPrivate bool, d net.Dialer) *net.Dialer {
	d.Control = Control(allowPrivate)
	return &d
}
