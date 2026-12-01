package helpers

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientIP(t *testing.T) {
	cases := []struct {
		name       string
		xff        string
		realIP     string
		remoteAddr string
		want       string
	}{
		{name: "single forwarded IPv4", xff: "203.0.113.7", remoteAddr: "10.0.0.1:5000", want: "203.0.113.7"},
		{
			// The production failure: nginx appends to a header the client already sent.
			name:       "proxy chain longer than the column takes the first entry",
			xff:        "2001:db8:85a3::8a2e:370:7334, 172.70.100.200, 10.0.0.1",
			remoteAddr: "127.0.0.1:5000",
			want:       "2001:db8:85a3::8a2e:370:7334",
		},
		{name: "spaces around entries", xff: "  198.51.100.4 ,10.0.0.1", want: "198.51.100.4"},
		{name: "garbage entries are skipped", xff: "unknown, <script>, 198.51.100.9", want: "198.51.100.9"},
		{name: "forwarded entry with port", xff: "198.51.100.4:8443", want: "198.51.100.4"},
		{name: "bracketed IPv6 with port", xff: "[2001:db8::1]:443", want: "2001:db8::1"},
		{name: "IPv4-mapped IPv6 is reported as IPv4", xff: "::ffff:192.0.2.1", want: "192.0.2.1"},
		{name: "zone is dropped", xff: "fe80::1%eth0", want: "fe80::1"},
		{name: "falls back to X-Real-IP", xff: "garbage", realIP: "192.0.2.50", remoteAddr: "127.0.0.1:1", want: "192.0.2.50"},
		{name: "falls back to RemoteAddr without its port", remoteAddr: "192.0.2.10:54321", want: "192.0.2.10"},
		{
			// [39-char IPv6]:port is 47 characters: the old code stored it raw.
			name:       "IPv6 RemoteAddr longer than the column once the port is stripped fits",
			remoteAddr: "[2001:0db8:85a3:0000:0000:8a2e:0370:7334]:54321",
			want:       "2001:db8:85a3::8a2e:370:7334",
		},
		{name: "nothing usable", xff: "unknown", remoteAddr: "pipe", want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/login", nil)
			r.RemoteAddr = tc.remoteAddr
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.realIP != "" {
				r.Header.Set("X-Real-IP", tc.realIP)
			}

			got := ClientIP(r)
			if got != tc.want {
				t.Fatalf("ClientIP() = %q, want %q", got, tc.want)
			}
			if len(got) > MaxClientIPLength {
				t.Fatalf("ClientIP() = %q is %d characters, over the column's %d", got, len(got), MaxClientIPLength)
			}
		})
	}
}

// Whatever arrives in the headers, the result must fit user_login_logs.ip_address.
func TestClientIPNeverExceedsColumn(t *testing.T) {
	long := strings.Repeat("ffff:", 20) + "1"
	for _, xff := range []string{
		long,
		strings.Repeat("203.0.113.250, ", 50),
		"ffff:ffff:ffff:ffff:ffff:ffff:255.255.255.255%" + strings.Repeat("z", 60),
	} {
		r := httptest.NewRequest("POST", "/login", nil)
		r.Header.Set("X-Forwarded-For", xff)
		r.RemoteAddr = "[" + long + "]:1"
		if got := ClientIP(r); len(got) > MaxClientIPLength {
			t.Fatalf("ClientIP() = %q is %d characters, over %d", got, len(got), MaxClientIPLength)
		}
	}
}
