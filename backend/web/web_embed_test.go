//go:build embed_ui

package web

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestDistributionHandler(t *testing.T) {
	handler := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
	}))

	get := func(path string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))

		return response
	}

	index := get("/")
	asset := regexp.MustCompile(`<script[^>]+src="([^"]+)"`).FindStringSubmatch(index.Body.String())

	if index.Code != http.StatusOK || len(asset) != 2 {
		t.Fatalf("expected embedded index with a script, got %d: %s", index.Code, index.Body.String())
	}

	script := get(asset[1])

	if script.Code != http.StatusOK || !strings.Contains(script.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("embedded script returned %d (%s)", script.Code, script.Header().Get("Content-Type"))
	}

	if index.Header().Get("Content-Security-Policy") != "frame-ancestors 'none'" ||
		index.Header().Get("X-Frame-Options") != "DENY" ||
		index.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("unexpected document headers: %v", index.Header())
	}

	missing := get("/missing.js")
	api := get("/api/unknown")

	if missing.Code != http.StatusNotFound || api.Code != http.StatusNotFound ||
		api.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("missing asset returned %d, unknown API route returned %d (%s)",
			missing.Code, api.Code, api.Header().Get("Content-Type"))
	}
}
