package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	EmulatorHost string
	ProjectID    string
	HTTPAddr     string
	DevHTTPAddr  string
	ConsolePort  string
}

func Load() (Config, error) {
	cfg := Config{
		EmulatorHost: strings.TrimSpace(os.Getenv("DATASTORE_EMULATOR_HOST")),
		ProjectID:    strings.TrimSpace(os.Getenv("DATASTORE_PROJECT_ID")),
		HTTPAddr:     strings.TrimSpace(os.Getenv("HTTP_ADDR")),
		DevHTTPAddr:  strings.TrimSpace(os.Getenv("DEV_HTTP_ADDR")),
		ConsolePort:  strings.TrimSpace(os.Getenv("COMPOSE_CONSOLE_PORT")),
	}

	if cfg.ProjectID == "" || cfg.ProjectID == "*detect-project-id*" {
		return Config{}, fmt.Errorf("DATASTORE_PROJECT_ID must specify an explicit project ID")
	}

	if err := validateAddress(cfg.EmulatorHost, true); err != nil {
		return Config{}, fmt.Errorf("DATASTORE_EMULATOR_HOST: %w", err)
	}

	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = "127.0.0.1:8080"
	}

	if err := validateAddress(cfg.HTTPAddr, false); err != nil {
		return Config{}, fmt.Errorf("HTTP_ADDR: %w", err)
	}

	if cfg.DevHTTPAddr != "" {
		host, _, _ := net.SplitHostPort(cfg.DevHTTPAddr)

		if err := validateAddress(cfg.DevHTTPAddr, true); err != nil || !net.ParseIP(host).IsLoopback() {
			return Config{}, fmt.Errorf("DEV_HTTP_ADDR must specify a loopback IP and numeric port")
		}
	}

	if cfg.ConsolePort != "" {
		if err := validatePort(cfg.ConsolePort); err != nil {
			return Config{}, fmt.Errorf("COMPOSE_CONSOLE_PORT: %w", err)
		}
	}

	return cfg, nil
}

func validateAddress(address string, requireHost bool) error {
	host, port, err := net.SplitHostPort(address)

	if err != nil || (requireHost && host == "") ||
		strings.ContainsAny(host, "/?#@ \\	\r\n") ||
		(strings.Contains(host, ":") && net.ParseIP(host) == nil) {
		return fmt.Errorf("expected a host and numeric port")
	}

	return validatePort(port)
}

func validatePort(port string) error {
	number, err := strconv.ParseUint(port, 10, 16)

	if err != nil || number == 0 || strconv.FormatUint(number, 10) != port {
		return fmt.Errorf("expected a port from 1 to 65535")
	}

	return nil
}
