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
					return ""
				}
				return tt.port
			})
			if (err != nil) != tt.invalid || cfg.Address != tt.address {
				t.Fatalf("Load(PORT=%q) = %+v, %v; want address %q, invalid=%v", tt.port, cfg, err, tt.address, tt.invalid)
			}
		})
	}
}

func TestAuthConfiguration(t *testing.T) {
	for _, values := range []map[string]string{{"ALLOW_INSECURE_HTTP": "yes"}, {"PUBLIC_ORIGIN": "https://demo.test/path"}, {"TRUSTED_PROXY_CIDRS": "any"}} {
		if _, err := Load(func(key string) string { return values[key] }); err == nil {
			t.Fatal(values)
		}
	}
	values := map[string]string{"ADMIN_PASSWORD": "secret", "ALLOW_INSECURE_HTTP": "true", "PUBLIC_ORIGIN": "http://localhost:5173", "TRUSTED_PROXY_CIDRS": "127.0.0.1/32, ::1/128"}
	cfg, err := Load(func(key string) string { return values[key] })
	if err != nil || cfg.Auth.Password != "secret" || !cfg.Auth.InsecureHTTP || len(cfg.Auth.TrustedProxies) != 2 {
		t.Fatalf("configuration failed: %v", err)
	}
}
