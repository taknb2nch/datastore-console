package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandlerRoutesAPI(t *testing.T) {
	handler := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, tc := range []struct {
		path string
		code int
	}{
		{"/api", http.StatusNoContent},
		{"/api/", http.StatusNoContent},
		{"/api/status", http.StatusNoContent},
		{"/apix", http.StatusNotFound},
		{"/api-foo", http.StatusNotFound},
	} {
		t.Run(tc.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))

			if response.Code != tc.code {
				t.Fatalf("got status %d, want %d", response.Code, tc.code)
			}
		})
	}
}
