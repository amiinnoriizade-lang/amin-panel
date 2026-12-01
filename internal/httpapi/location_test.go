package httpapi

import (
	"net"
	"testing"
)

func TestIsPublicServerIP(t *testing.T) {
	cases := []struct { ip string; want bool }{
		{"8.8.8.8", true}, {"1.1.1.1", true}, {"192.168.1.10", false},
		{"10.0.0.1", false}, {"127.0.0.1", false}, {"169.254.1.1", false},
		{"224.0.0.1", false}, {"", false},
	}
	for _, tc := range cases {
		t.Run(tc.ip, func(t *testing.T) {
			var parsed net.IP
			if tc.ip != "" { parsed = net.ParseIP(tc.ip) }
			if got := isPublicServerIP(parsed); got != tc.want { t.Fatalf("isPublicServerIP(%q) = %v, want %v", tc.ip, got, tc.want) }
		})
	}
}

func TestIsAllowedLandmarkImageURL(t *testing.T) {
	cases := []struct { raw string; want bool }{
		{"https://upload.wikimedia.org/wikipedia/commons/a/a1/example.jpg", true},
		{"http://upload.wikimedia.org/example.jpg", false},
		{"https://commons.wikimedia.org/example.jpg", false},
		{"https://upload.wikimedia.org.evil.example/example.jpg", false},
		{"javascript:alert(1)", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := isAllowedLandmarkImageURL(tc.raw); got != tc.want { t.Errorf("isAllowedLandmarkImageURL(%q) = %v, want %v", tc.raw, got, tc.want) }
	}
}
