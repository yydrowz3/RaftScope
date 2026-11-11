// Package config reads process configuration without depending on cluster state.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"

	"kvserver-demo/internal/auth"
)

type Config struct {
	Address   string
	Auth      auth.Config
	StaticDir string
}

// LoadEnvironment loads optional dotenv defaults before validating configuration.
// Existing environment variables, including empty values, take precedence.
func LoadEnvironment(filename string) (Config, error) {
	if err := godotenv.Load(filename); err != nil && !errors.Is(err, os.ErrNotExist) {
		// Parser errors may include source lines containing credentials.
		return Config{}, fmt.Errorf("could not load dotenv file %q", filename)
	}
	return Load(os.Getenv)
}

// Load accepts an environment lookup so configuration is testable without
// mutating process-wide environment variables. An unset/empty PORT uses 8080.
func Load(getenv func(string) string) (Config, error) {
	port := getenv("PORT")
	if port == "" {
		port = "8080"
	}
	for _, digit := range port {
		if digit < '0' || digit > '9' {
			return Config{}, fmt.Errorf("PORT must be a decimal integer between 1 and 65535")
		}
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return Config{}, fmt.Errorf("PORT must be a decimal integer between 1 and 65535")
	}
	cfg := Config{Address: net.JoinHostPort("0.0.0.0", strconv.Itoa(n)), Auth: auth.Config{Password: getenv("ADMIN_PASSWORD"), PublicOrigin: getenv("PUBLIC_ORIGIN")}}
	cfg.StaticDir = getenv("STATIC_DIR")
	local := getenv("ALLOW_INSECURE_HTTP")
	if local != "" && local != "true" && local != "false" {
		return Config{}, fmt.Errorf("ALLOW_INSECURE_HTTP must be true or false")
	}
	cfg.Auth.InsecureHTTP = local == "true"
	if origin := cfg.Auth.PublicOrigin; origin != "" {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return Config{}, fmt.Errorf("PUBLIC_ORIGIN must be an http(s) origin without path")
		}
	}
	cfg.Auth.SameSite = http.SameSiteStrictMode
	switch getenv("SESSION_SAME_SITE") {
	case "", "strict":
	case "none":
		if cfg.Auth.InsecureHTTP || (cfg.Auth.PublicOrigin != "" && !strings.HasPrefix(cfg.Auth.PublicOrigin, "https://")) {
			return Config{}, fmt.Errorf("SESSION_SAME_SITE=none requires ALLOW_INSECURE_HTTP=false and HTTPS PUBLIC_ORIGIN when configured")
		}
		cfg.Auth.SameSite = http.SameSiteNoneMode
	default:
		return Config{}, fmt.Errorf("SESSION_SAME_SITE must be strict or none")
	}
	if proxies := getenv("TRUSTED_PROXY_CIDRS"); proxies != "" {
		for _, value := range strings.Split(proxies, ",") {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
			if err != nil {
				return Config{}, fmt.Errorf("invalid TRUSTED_PROXY_CIDRS prefix")
			}
			cfg.Auth.TrustedProxies = append(cfg.Auth.TrustedProxies, prefix)
		}
	}
	return cfg, nil
}
