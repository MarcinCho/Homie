package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"mealplan/internal/config"
)

func TestClientIP(t *testing.T) {
	srv := &Server{
		cfg: config.Config{
			TrustedProxies: []netip.Prefix{
				netip.MustParsePrefix("10.0.0.0/8"),
				netip.MustParsePrefix("172.16.0.0/12"),
				netip.MustParsePrefix("fc00::/7"),
			},
		},
	}

	tests := []struct {
		name       string
		remoteAddr string
		xff        []string
		want       string
	}{
		{
			name:       "untrusted remote ignores XFF",
			remoteAddr: "192.0.2.50:5555",
			xff:        []string{"203.0.113.10"},
			want:       "192.0.2.50",
		},
		{
			name:       "trusted remote without XFF returns remote host",
			remoteAddr: "10.0.0.5:1234",
			want:       "10.0.0.5",
		},
		{
			name:       "trusted chain returns first untrusted from right",
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"198.51.100.10, 172.16.0.2, 10.1.2.3"},
			want:       "198.51.100.10",
		},
		{
			name:       "spoofed left entry does not override real client IP",
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"1.2.3.4, 203.0.113.42, 10.1.2.3"},
			want:       "203.0.113.42",
		},
		{
			name:       "empty and unparseable entries are skipped",
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"1.2.3.4, 203.0.113.77, , not-an-ip, 10.1.2.3"},
			want:       "203.0.113.77",
		},
		{
			name:       "all trusted proxies falls back to remote host",
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"172.16.1.1, 10.1.2.3"},
			want:       "10.0.0.5",
		},
		{
			name:       "multiple XFF headers take rightmost untrusted",
			remoteAddr: "10.0.0.5:1234",
			xff:        []string{"1.2.3.4", "203.0.113.88, 10.1.2.3"},
			want:       "203.0.113.88",
		},
		{
			name:       "ipv6 trusted proxy and client",
			remoteAddr: "[fd00::1]:4321",
			xff:        []string{"2001:db8::9, fd00::2"},
			want:       "2001:db8::9",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remoteAddr
			for _, v := range tc.xff {
				req.Header.Add("X-Forwarded-For", v)
			}
			got := srv.clientIP(req)
			if got != tc.want {
				t.Fatalf("clientIP() = %q, want %q", got, tc.want)
			}
		})
	}
}
