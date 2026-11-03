package config

import "testing"

func TestPort(t *testing.T) {
	for _, tt := range []struct {
		port, address string
		invalid       bool
	}{
		{"", "0.0.0.0:8080", false},
		{"10000", "0.0.0.0:10000", false},
		{"1", "0.0.0.0:1", false},
		{"65535", "0.0.0.0:65535", false},
		{"00080", "0.0.0.0:80", false},
		{"0", "", true}, {"65536", "", true}, {"-1", "", true},
		{"+80", "", true}, {" 8080", "", true}, {"8080 ", "", true},
		{"8.0", "", true}, {"http", "", true}, {"80\n", "", true},
		{"9999999999999999999999999", "", true},
	} {
		t.Run(tt.port, func(t *testing.T) {
			t.Parallel()
			cfg, err := Load(func(key string) string {
				if key != "PORT" {
					t.Fatalf("unexpected environment lookup: %s", key)
				}
				return tt.port
			})
			if (err != nil) != tt.invalid || cfg.Address != tt.address {
				t.Fatalf("Load(PORT=%q) = %+v, %v; want address %q, invalid=%v", tt.port, cfg, err, tt.address, tt.invalid)
			}
		})
	}
}
