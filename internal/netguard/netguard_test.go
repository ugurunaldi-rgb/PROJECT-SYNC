package netguard

import (
	"errors"
	"net"
	"net/netip"
	"testing"
)

func TestPublic(t *testing.T) {
	for ip, want := range map[string]bool{"8.8.8.8": true, "2606:4700::1111": true, "127.0.0.1": false, "10.1.2.3": false,
		"192.168.1.5": false, "169.254.169.254": false, "::1": false, "fd00::1": false, "::ffff:10.0.0.1": false, "100.100.1.1": false, "0.0.0.0": false} {
		if got := Public(netip.MustParseAddr(ip)); got != want {
			t.Errorf("Public(%s) = %v", ip, got)
		}
	}
}

func TestDialRefusesLoopback(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	if _, err := Dialer(false, net.Dialer{}).Dial("tcp", ln.Addr().String()); !errors.Is(err, ErrPrivate) {
		t.Fatalf("err = %v", err)
	}
	c, err := Dialer(true, net.Dialer{}).Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}
