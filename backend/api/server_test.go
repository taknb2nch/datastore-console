package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStatus(t *testing.T) {
	for _, probeErr := range []error{nil, errors.New("emulator unavailable"), context.DeadlineExceeded} {
		handler := NewHandler("127.0.0.1:8080", connectionProbe{probe: func(ctx context.Context) error {
			if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > statusTimeout {
				t.Fatal("expected bounded connection check")
			}

			return probeErr
		}})

		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "http://127.0.0.1:8080/api/status", nil))

		if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" ||
			response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected status response: %d %v", response.Code, response.Header())
		}

		var result Status

		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}

		if result.Version != "dev" {
			t.Fatalf("version = %q, want dev", result.Version)
		}

		if result.Connected != (probeErr == nil) {
			t.Fatalf("connected = %v for probe error %v", result.Connected, probeErr)
		}

		if probeErr != nil && (result.Message == nil || !strings.Contains(*result.Message, probeErr.Error())) {
			t.Fatalf("missing probe error in %s", response.Body.String())
		}
	}
}

func TestRequestAuthority(t *testing.T) {
	tests := []struct {
		name, bind, host string
		origins          []string
		want             int
	}{
		{"loopback", "127.0.0.1:8080", "127.0.0.1:8080", nil, 200},
		{"localhost alias", "127.0.0.1:8080", "localhost:8080", []string{"http://localhost:8080"}, 200},
		{"localhost bind", "localhost:8080", "127.0.0.1:8080", nil, 200},
		{"container", "0.0.0.0:8080", "localhost:8080", []string{"http://localhost:8080"}, 200},
		{"IPv6", "[::]:8080", "[::1]:8080", nil, 200},
		{"default HTTP port", "127.0.0.1:80", "127.0.0.1:80", []string{"http://127.0.0.1"}, 200},
		{"foreign host", "0.0.0.0:8080", "example.com:8080", nil, 400},
		{"missing host", "127.0.0.1:8080", "", nil, 400},
		{"wrong port", "127.0.0.1:8080", "127.0.0.1:8081", nil, 400},
		{"development proxy disabled", "127.0.0.1:8080", "127.0.0.1:5173", nil, 400},
		{"foreign origin", "127.0.0.1:8080", "127.0.0.1:8080", []string{"https://example.com"}, 400},
		{"different scheme", "127.0.0.1:8080", "127.0.0.1:8080", []string{"https://127.0.0.1:8080"}, 400},
		{"empty origin", "127.0.0.1:8080", "127.0.0.1:8080", []string{""}, 400},
		{"opaque origin", "127.0.0.1:8080", "127.0.0.1:8080", []string{"null"}, 400},
		{"multiple origins", "127.0.0.1:8080", "127.0.0.1:8080", []string{"http://127.0.0.1:8080", "http://example.com"}, 400},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewHandler(tt.bind, connectionProbe{probe: func(context.Context) error {
				if tt.want != 200 {
					t.Fatal("invalid request reached the emulator probe")
				}

				return nil
			}})

			request := httptest.NewRequest("GET", "/api/status", nil)
			request.Host = tt.host

			for _, origin := range tt.origins {
				request.Header.Add("Origin", origin)
			}

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != tt.want {
				t.Fatalf("status = %d, want %d", response.Code, tt.want)
			}

			if tt.want == http.StatusBadRequest {
				var body Error

				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil ||
					body.Error.Code != INVALIDARGUMENT || body.Error.Message == "" {
					t.Fatalf("unexpected error response: %s", response.Body.String())
				}
			}
		})
	}
}

func TestDevelopmentRequestAuthority(t *testing.T) {
	tests := []struct {
		name, developmentAddr, host, origin string
		want                                int
	}{
		{"Vite proxy", "127.0.0.1:5173", "127.0.0.1:5173", "http://127.0.0.1:5173", http.StatusOK},
		{"IPv6 Vite proxy", "[::1]:5173", "[::1]:5173", "http://[::1]:5173", http.StatusOK},
		{"direct API", "127.0.0.1:5173", "127.0.0.1:8080", "http://127.0.0.1:8080", http.StatusOK},
		{"wrong development host", "127.0.0.1:5173", "localhost:5173", "http://localhost:5173", http.StatusBadRequest},
		{"wrong development port", "127.0.0.1:5173", "127.0.0.1:5174", "http://127.0.0.1:5174", http.StatusBadRequest},
		{"cross-origin through proxy", "127.0.0.1:5173", "127.0.0.1:5173", "http://127.0.0.1:8080", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewHandlerWithPorts("127.0.0.1:8080", tt.developmentAddr, "", connectionProbe{
				probe: func(context.Context) error {
					if tt.want != http.StatusOK {
						t.Fatal("invalid request reached the emulator probe")
					}

					return nil
				},
			})
			request := httptest.NewRequest("GET", "/api/status", nil)
			request.Host = tt.host
			request.Header.Set("Origin", tt.origin)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != tt.want {
				t.Fatalf("status = %d, want %d", response.Code, tt.want)
			}
		})
	}
}

func TestComposeHostAndOrigin(t *testing.T) {
	store := connectionProbe{probe: func(context.Context) error { return nil }}

	for _, setup := range []struct{ bind, published string }{
		{"8080", "8080"},
		{"8080", "8092"},
		{"8081", "8080"}, // Exercise the published port independently of the listener.
	} {
		t.Run(setup.bind+"-to-"+setup.published, func(t *testing.T) {
			port := setup.published
			handler := NewHandlerWithPorts("0.0.0.0:"+setup.bind, "", port, store)
			ip := "127.0.0.1:" + port
			local := "localhost:" + port

			for _, tt := range []struct {
				host, origin string
				want         int
			}{
				{ip, "", 200},
				{local, "", 200},
				{ip, "http://" + ip, 200},
				{local, "http://" + local, 200},
				{local, "http://" + ip, 400},
				{ip, "http://" + local, 400},
				{"localhost:" + setup.bind, "", 200},
				{local, "https://" + local, 400},
				{local, "http://localhost:8093", 400},
				{"example.org:" + port, "", 400},
				{"localhost:8093", "", 400},
			} {
				request := httptest.NewRequest("GET", "/api/status", nil)
				request.Host = tt.host

				if tt.origin != "" {
					request.Header.Set("Origin", tt.origin)
				}

				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)

				if response.Code != tt.want {
					t.Errorf("Host %q Origin %q: got %d, want %d", tt.host, tt.origin, response.Code, tt.want)
				}
			}
		})
	}
}

func TestRoutingErrors(t *testing.T) {
	handler := NewHandler("127.0.0.1:8080", connectionProbe{probe: func(context.Context) error {
		t.Fatal("routing error reached the emulator probe")

		return nil
	}})

	tests := []struct {
		method, path string
		status       int
		code         ErrorErrorCode
		allow        string
	}{
		{"GET", "/api/unknown", http.StatusNotFound, NOTFOUND, ""},
		{"POST", "/api/status", http.StatusMethodNotAllowed, INVALIDARGUMENT, "GET, HEAD"},
		{"POST", "/api/namespaces", http.StatusMethodNotAllowed, INVALIDARGUMENT, "GET, HEAD"},
		{"POST", "/api/kinds", http.StatusMethodNotAllowed, INVALIDARGUMENT, "GET, HEAD"},
		{"POST", "/api/entities", http.StatusMethodNotAllowed, INVALIDARGUMENT, "GET, HEAD"},
	}

	for _, tt := range tests {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(tt.method, "http://127.0.0.1:8080"+tt.path, nil))

		if response.Code != tt.status || response.Header().Get("Allow") != tt.allow {
			t.Fatalf("%s %s: unexpected status or Allow: %d %v", tt.method, tt.path, response.Code, response.Header())
		}

		var body Error

		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Error.Code != tt.code {
			t.Fatalf("%s %s: unexpected body %s", tt.method, tt.path, response.Body.String())
		}
	}
}

type connectionProbe struct {
	consoleStore
	probe func(context.Context) error
}

func (p connectionProbe) CheckConnection(ctx context.Context) error {
	return p.probe(ctx)
}
