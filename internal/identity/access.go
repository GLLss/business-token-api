package identity

import (
	"net"
	"net/netip"
	"strings"
)

func ClientIPAllowed(cidrs []string, remoteAddr string) bool {
	ipText := remoteAddr
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		ipText = host
	}
	ipText = strings.Trim(ipText, "[]")
	ip, err := netip.ParseAddr(ipText)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	for _, raw := range cidrs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if raw == "*" || raw == "0.0.0.0/0" || raw == "::/0" {
			return true
		}
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			continue
		}
		if prefix.Addr().Is4() != ip.Is4() {
			if prefix.Addr().Is4In6() {
				prefix = netip.PrefixFrom(prefix.Addr().Unmap(), prefix.Bits())
			} else {
				continue
			}
		}
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func policyError(status int, code, message string) *PolicyError {
	return &PolicyError{Status: status, Code: code, Message: message}
}
