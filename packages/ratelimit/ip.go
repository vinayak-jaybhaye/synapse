package ratelimit

import (
	"fmt"
	"net"
	"net/netip"
	"strings"
)

// IPSubject collapses IPv4-mapped addresses and IPv6 privacy addresses in the
// same /64, so changing the interface identifier does not reset an IP limit.
func IPSubject(raw string) string {
	if host, _, err := net.SplitHostPort(raw); err == nil {
		raw = host
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return "unknown"
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

func ParseProxyCIDRs(value string) ([]netip.Prefix, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var prefixes []netip.Prefix
	for _, part := range strings.Split(value, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR")
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes, nil
}

// ProxyIPSubject trusts an X-Real-IP header only from an explicitly trusted
// proxy. The bundled nginx configuration replaces this header itself.
func ProxyIPSubject(remoteAddr, realIP string, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return IPSubject(remoteAddr)
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return IPSubject(host)
	}
	for _, prefix := range trusted {
		if prefix.Contains(peer.Unmap()) {
			if addr, err := netip.ParseAddr(realIP); err == nil {
				return IPSubject(addr.String())
			}
			break
		}
	}
	return IPSubject(peer.String())
}
