package api

import "testing"

func TestValidHost(t *testing.T) {
	tests := []struct {
		host string
		want bool
	}{
		{"example.com:99999", false},
		{"example.com:0", false},
		{"a:65536", false},
		{"example.com:1", true},
		{"example.com:65535", true},
		{"[::1]:80", true},
		{"example.com", true},
		// RFC 3986 allows an empty port; a browser reads it as the default.
		{"example.com:", true},
	}
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			if got := validHost(tt.host); got != tt.want {
				t.Errorf("validHost(%q) = %v, want %v", tt.host, got, tt.want)
			}
		})
	}
}
