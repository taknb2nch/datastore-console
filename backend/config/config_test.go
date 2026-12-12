package config

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name, emulator, project, httpAddr, wantAddr, wantError string
	}{
		{"default", "firestore:8081", "test-project", "", "127.0.0.1:8080", ""},
		{"custom", "[::1]:8081", "test-project", "0.0.0.0:8080", "0.0.0.0:8080", ""},
		{"wildcard", "firestore:8081", "test-project", ":8080", ":8080", ""},
		{"surrounding spaces", " firestore:8081 ", " test-project ", " :8080 ", ":8080", ""},
		{"missing emulator", "", "test-project", "", "", "DATASTORE_EMULATOR_HOST"},
		{"missing project", "firestore:8081", " ", "", "", "DATASTORE_PROJECT_ID"},
		{"auto project", "firestore:8081", "*detect-project-id*", "", "", "DATASTORE_PROJECT_ID"},
		{"invalid emulator", "https://firestore:8081", "test-project", "", "", "DATASTORE_EMULATOR_HOST"},
		{"missing emulator port", "firestore", "test-project", "", "", "DATASTORE_EMULATOR_HOST"},
		{"zero port", "firestore:8081", "test-project", ":0", "", "HTTP_ADDR"},
		{"leading zero", "firestore:8081", "test-project", ":08080", "", "HTTP_ADDR"},
		{"invalid listen address", "firestore:8081", "test-project", ":65536", "", "HTTP_ADDR"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATASTORE_EMULATOR_HOST", tt.emulator)
			t.Setenv("DATASTORE_PROJECT_ID", tt.project)
			t.Setenv("HTTP_ADDR", tt.httpAddr)
			t.Setenv("DEV_HTTP_ADDR", "")
			t.Setenv("COMPOSE_CONSOLE_PORT", "")
			t.Setenv("CONSOLE_PORT", "invalid")

			cfg, err := Load()

			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("error = %v, want %s", err, tt.wantError)
				}

				return
			}

			want := Config{EmulatorHost: strings.TrimSpace(tt.emulator), ProjectID: strings.TrimSpace(tt.project), HTTPAddr: tt.wantAddr}

			if err != nil || cfg != want {
				t.Fatalf("Load() = %+v, %v, want %+v", cfg, err, want)
			}
		})
	}
}

func TestDevelopmentAddress(t *testing.T) {
	t.Setenv("COMPOSE_CONSOLE_PORT", "")
	t.Setenv("CONSOLE_PORT", "invalid")
	t.Setenv("DATASTORE_EMULATOR_HOST", "127.0.0.1:18081")
	t.Setenv("DATASTORE_PROJECT_ID", "datastore-console-test")
	t.Setenv("HTTP_ADDR", "")

	for _, addr := range []string{"127.0.0.1:5173", "[::1]:5173", "0.0.0.0:5173", "localhost:5173", "127.0.0.1:0"} {
		t.Run(addr, func(t *testing.T) {
			t.Setenv("DEV_HTTP_ADDR", addr)
			cfg, err := Load()

			if addr == "127.0.0.1:5173" || addr == "[::1]:5173" {
				if err != nil || cfg.DevHTTPAddr != addr {
					t.Fatalf("development address = %q, error = %v", cfg.DevHTTPAddr, err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), "DEV_HTTP_ADDR") {
				t.Fatalf("expected development address error, got %v", err)
			}
		})
	}
}

func TestConsolePort(t *testing.T) {
	t.Setenv("DEV_HTTP_ADDR", "")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("DATASTORE_EMULATOR_HOST", "127.0.0.1:18081")
	t.Setenv("DATASTORE_PROJECT_ID", "datastore-console-test")
	t.Setenv("COMPOSE_CONSOLE_PORT", " 8092 ")
	cfg, err := Load()

	if err != nil || cfg.ConsolePort != "8092" {
		t.Fatalf("console port = %q, error = %v", cfg.ConsolePort, err)
	}

	for _, port := range []string{"0", "65536", "abc", "localhost:8092"} {
		t.Setenv("COMPOSE_CONSOLE_PORT", port)

		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "COMPOSE_CONSOLE_PORT") {
			t.Errorf("expected COMPOSE_CONSOLE_PORT error for %q, got %v", port, err)
		}
	}
}
