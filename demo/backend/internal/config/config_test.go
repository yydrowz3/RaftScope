package config

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadEnvironment(t *testing.T) {
	for _, tt := range []struct {
		name      string
		contents  string
		missing   bool
		overrides map[string]string
		port      string
		password  string
		origin    string
		insecure  bool
		invalid   bool
	}{
		{name: "dotenv", contents: "PORT=9090\nexport ADMIN_PASSWORD='local # password'\nALLOW_INSECURE_HTTP=true\nPUBLIC_ORIGIN=http://localhost:5173\n", port: "9090", password: "local # password", origin: "http://localhost:5173", insecure: true},
		{name: "dotenv origin", contents: "PUBLIC_ORIGIN=https://frontend.test\n", port: "8080", origin: "https://frontend.test"},
		{name: "empty origin overrides dotenv", contents: "PUBLIC_ORIGIN=https://frontend.test\n", overrides: map[string]string{"PUBLIC_ORIGIN": ""}, port: "8080"},
		{name: "environment wins", contents: "PORT=9090\nADMIN_PASSWORD=file-password\n", overrides: map[string]string{"PORT": "10000", "ADMIN_PASSWORD": "process-password"}, port: "10000", password: "process-password"},
		{name: "empty environment wins", contents: "ADMIN_PASSWORD=file-password\n", overrides: map[string]string{"ADMIN_PASSWORD": ""}, port: "8080"},
		{name: "missing file", missing: true, overrides: map[string]string{"PORT": "10000"}, port: "10000"},
		{name: "invalid dotenv", contents: "ADMIN_PASSWORD=\"do-not-log-this-secret\n", invalid: true},
		{name: "invalid configuration", contents: "PORT=65536\n", invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnvironment(t)
			for key, value := range tt.overrides {
				t.Setenv(key, value)
			}
			filename := filepath.Join(t.TempDir(), ".env")
			if !tt.missing {
				if err := os.WriteFile(filename, []byte(tt.contents), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := LoadEnvironment(filename)
			if (err != nil) != tt.invalid {
				t.Fatalf("LoadEnvironment error = %v; want invalid=%v", err, tt.invalid)
			}
			if err != nil {
				if strings.Contains(err.Error(), "do-not-log-this-secret") {
					t.Fatal("dotenv error disclosed source contents")
				}
				return
			}
			if cfg.Address != "0.0.0.0:"+tt.port || cfg.Auth.Password != tt.password || cfg.Auth.PublicOrigin != tt.origin || cfg.Auth.InsecureHTTP != tt.insecure {
				t.Fatal("loaded configuration does not match expected dotenv/environment values")
			}
		})
	}
}

func TestLoadEnvironmentUnreadableFile(t *testing.T) {
	clearConfigEnvironment(t)
	if _, err := LoadEnvironment(t.TempDir()); err == nil {
		t.Fatal("expected an error when dotenv path is a directory")
	}
}

func clearConfigEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{"PORT", "ADMIN_PASSWORD", "ALLOW_INSECURE_HTTP", "PUBLIC_ORIGIN", "TRUSTED_PROXY_CIDRS", "STATIC_DIR", "SESSION_SAME_SITE"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSessionSameSiteConfiguration(t *testing.T) {
	for _, tc := range []struct {
		mode, origin, insecure string
		want                   http.SameSite
		invalid                bool
	}{
		{"", "", "", http.SameSiteStrictMode, false},
		{"strict", "http://localhost:5173", "true", http.SameSiteStrictMode, false},
		{"none", "https://frontend.test", "false", http.SameSiteNoneMode, false},
		{"none", "https://frontend.test", "true", 0, true},
		{"none", "http://frontend.test", "false", 0, true},
		{"none", "", "false", http.SameSiteNoneMode, false},
		{"none", "", "", http.SameSiteNoneMode, false},
		{"none", "", "true", 0, true},
		{"lax", "https://frontend.test", "false", 0, true},
	} {
		values := map[string]string{"SESSION_SAME_SITE": tc.mode, "PUBLIC_ORIGIN": tc.origin, "ALLOW_INSECURE_HTTP": tc.insecure}
		cfg, err := Load(func(key string) string { return values[key] })
		if (err != nil) != tc.invalid || (err == nil && cfg.Auth.SameSite != tc.want) {
			t.Fatalf("mode=%q origin=%q insecure=%q: sameSite=%v err=%v", tc.mode, tc.origin, tc.insecure, cfg.Auth.SameSite, err)
		}
	}
}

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
