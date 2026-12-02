package helpers

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// MaxClientIPLength is the width of user_login_logs.ip_address (VARCHAR(45)), the
// longest textual form of an IPv6 address.
const MaxClientIPLength = 45

// ClientIP returns the address of the client that sent r, as one normalized IP that
// always fits in MaxClientIPLength characters, or "" if none can be found.
//
// It looks, in order, at:
//  1. X-Forwarded-For: the first entry that parses as an IP. Behind nginx's
//     $proxy_add_x_forwarded_for this header is a comma-separated chain
//     ("client, proxy1, proxy2"), so the raw value can be any length. Storing it whole
//     overflowed VARCHAR(45) and failed the login with a 500 for anyone whose request
//     already carried the header, such as visitors behind a corporate proxy.
//  2. X-Real-IP.
//  3. r.RemoteAddr, the TCP peer, which carries a port ("[2001:db8::1]:54321").
//
// Entries that are not IP addresses are skipped rather than stored, so a forged header
// cannot write arbitrary text into the login log. The first X-Forwarded-For entry is
// whatever the client claims; it is recorded for information, not trusted for access.
func ClientIP(r *http.Request) string {
	for _, entry := range strings.Split(r.Header.Get("X-Forwarded-For"), ",") {
		if ip, ok := parseIP(entry); ok {
			return ip
		}
	}
	if ip, ok := parseIP(r.Header.Get("X-Real-IP")); ok {
		return ip
	}
	if ip, ok := parseIP(r.RemoteAddr); ok {
		return ip
	}
	return ""
}

// parseIP accepts a bare IP ("203.0.113.7", "2001:db8::1") or one with a port
// ("203.0.113.7:443", "[2001:db8::1]:443") and returns it normalized, without zone.
func parseIP(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}

	addr, err := netip.ParseAddr(strings.Trim(s, "[]"))
	if err != nil {
		host, _, splitErr := net.SplitHostPort(s)
		if splitErr != nil {
			return "", false
		}
		if addr, err = netip.ParseAddr(host); err != nil {
			return "", false
		}
	}

	ip := addr.WithZone("").Unmap().String()
	if len(ip) > MaxClientIPLength {
		return "", false
	}
	return ip, true
}
