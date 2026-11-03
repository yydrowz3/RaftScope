// Package config reads process configuration without depending on cluster state.
package config

import (
	"fmt"
	"net"
	"strconv"
)

type Config struct {
	Address string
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
	return Config{Address: net.JoinHostPort("0.0.0.0", strconv.Itoa(n))}, nil
}
