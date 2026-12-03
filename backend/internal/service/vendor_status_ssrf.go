package service

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// errVendorStatusTargetNotAllowed is returned when an outbound vendor status
// request or redirect targets a host that fails the SSRF policy.
var errVendorStatusTargetNotAllowed = errors.New("vendor status outbound target is not allowed")

// isPublicResolvedAddr reports whether addr is a publicly routable address,
// reusing the channel monitor SSRF block list.
func isPublicResolvedAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	return !isPrivateIP(net.IP(addr.Unmap().AsSlice()))
}

// isNonCanonicalIPv4Host rejects shorthand/integer/octal/hex IPv4 literals
// (e.g. 2130706433, 127.1, 0x7f000001, 0177.0.0.1) that bypass canonical
// net.ParseIP / netip.ParseAddr literal checks.
func isNonCanonicalIPv4Host(host string) bool {
	if host == "" {
		return false
	}
	parts := strings.Split(host, ".")
	if len(parts) < 1 || len(parts) > 4 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		if _, err := strconv.ParseUint(part, 0, 64); err == nil {
			continue
		}
		allDigits := true
		for i := 0; i < len(part); i++ {
			if part[i] < '0' || part[i] > '9' {
				allDigits = false
				break
			}
		}
		if !allDigits {
			return false
		}
	}
	return true
}
