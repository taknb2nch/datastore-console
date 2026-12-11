package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cloud.google.com/go/datastore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const deleteSelectedURL = "http://127.0.0.1:8080/api/entities/delete"
const deleteAllURL = "http://127.0.0.1:8080/api/entities/delete-all"

type deletionStore struct {
	consoleStore
	remove    func([]*datastore.Key) error
	removeAll func(string, string) error
}

func (s deletionStore) DeleteEntities(_ context.Context, keys []*datastore.Key) error {
	return s.remove(keys)
}

func (s deletionStore) DeleteAllEntities(_ context.Context, namespace, kind string) error {
	return s.removeAll(namespace, kind)
}

func deleteKeysBody(t *testing.T, keys ...*datastore.Key) string {
	t.Helper()
	body := DeleteRequest{Keys: make([]string, 0, len(keys))}

	for _, key := range keys {
		body.Keys = append(body.Keys, key.Encode())
	}

	encoded, err := json.Marshal(body)

	if err != nil {
		t.Fatal(err)
	}

	return string(encoded)
}

func TestDeleteRejectsInvalidRequests(t *testing.T) {
	handler := NewHandler("127.0.0.1:8080", deletionStore{})
	key := datastore.NameKey("Item", "name", nil)
	other := datastore.NameKey("Item", "name", nil)
	other.Namespace = "other"
	metadata := datastore.NameKey("__kind__", "Item", nil)
	incomplete := datastore.IncompleteKey("Item", nil)

	for _, tc := range []struct {
		name, method, url, contentType, body string
	}{
		{"single wrong kind", "DELETE", strings.Replace(entityURL(key), "kind=Item", "kind=Other", 1), "", ""},
		{"single incomplete", "DELETE", entityURL(incomplete), "", ""},
		{"single metadata", "DELETE", entityURL(metadata), "", ""},
		{"selected metadata", "POST", deleteSelectedURL + "?kind=__kind__", "application/json", deleteKeysBody(t, metadata)},
		{"selected wrong namespace", "POST", deleteSelectedURL + "?kind=Item", "application/json", deleteKeysBody(t, key, other)},
		{"selected incomplete", "POST", deleteSelectedURL + "?kind=Item", "application/json", deleteKeysBody(t, key, incomplete)},
		{"selected repeated kind", "POST", deleteSelectedURL + "?kind=Item&kind=Other", "application/json", deleteKeysBody(t, key)},
		{"selected empty", "POST", deleteSelectedURL + "?kind=Item", "application/json", `{"keys":[]}`},
		{"selected wrong type", "POST", deleteSelectedURL + "?kind=Item", "text/plain", deleteKeysBody(t, key)},
		{"all metadata", "POST", deleteAllURL, "application/json", `{"namespace":"","kind":"__kind__"}`},
		{"all missing namespace", "POST", deleteAllURL, "application/json", `{"kind":"Item"}`},
		{"all null namespace", "POST", deleteAllURL, "application/json", `{"namespace":null,"kind":"Item"}`},
		{"all missing kind", "POST", deleteAllURL, "application/json", `{"namespace":""}`},
		{"all trailing JSON", "POST", deleteAllURL, "application/json", `{"namespace":"","kind":"Item"} {}`},
		{"all unknown field", "POST", deleteAllURL, "application/json", `{"namespace":"","kind":"Item","sort":"name"}`},
		{"all wrong type", "POST", deleteAllURL, "text/plain", `{"namespace":"","kind":"Item"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := entityRequest(handler, tc.method, tc.url, tc.contentType, tc.body)

			if response.Code != http.StatusBadRequest {
				t.Fatalf("got %d: %s", response.Code, response.Body)
			}
		})
	}

	for _, origin := range []string{"http://evil.test", "null", "http://localhost:8080"} {
		req := httptest.NewRequest("POST", deleteAllURL, strings.NewReader(`{"namespace":"","kind":"Item"}`))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)

		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "Invalid Origin") {
			t.Fatalf("origin %q: %d %s", origin, response.Code, response.Body)
		}
	}
}

func TestDeleteRoutesRejectWrongMethodAndHost(t *testing.T) {
	handler := NewHandler("127.0.0.1:8080", deletionStore{})

	for _, target := range []string{deleteSelectedURL, deleteAllURL} {
		response := entityRequest(handler, "GET", target, "", "")

		if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "POST" {
			t.Errorf("GET %s: %d, Allow %q", target, response.Code, response.Header().Get("Allow"))
		}
	}

	target := strings.Replace(deleteAllURL, "127.0.0.1", "external.test", 1)
	response := entityRequest(handler, "POST", target, "application/json", `{"namespace":"","kind":"Item"}`)

	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "Invalid Host") {
		t.Fatalf("invalid Host: %d %s", response.Code, response.Body)
	}
}

func TestDeleteSuccessAndError(t *testing.T) {
	key := datastore.IDKey("Item", 9007199254740993, datastore.NameKey("Parent", "ancestor", nil))
	calls := 0
	handler := NewHandler("127.0.0.1:8080", deletionStore{
		remove: func(keys []*datastore.Key) error {
			calls++

			if len(keys) != 1 || !keys[0].Equal(key) {
				t.Fatalf("unexpected deletion target: %v", keys)
			}

			return nil
		},
		removeAll: func(namespace, kind string) error {
			calls++

			if kind != "Item" {
				t.Fatalf("unexpected kind: %q", kind)
			}

			if namespace == "fail" {
				return status.Error(codes.Unavailable, "injected batch failure")
			}

			if namespace != "" {
				t.Fatalf("unexpected namespace: %q", namespace)
			}

			return nil
		},
	})

	for _, response := range []*httptest.ResponseRecorder{
		entityRequest(handler, "DELETE", entityURL(key), "", ""),
		entityRequest(handler, "POST", deleteSelectedURL+"?kind=Item", "application/json", deleteKeysBody(t, key, key)),
		entityRequest(handler, "POST", deleteAllURL, "application/json; charset=utf-8", `{"namespace":"","kind":"Item"}`),
	} {
		if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
			t.Fatalf("got %d: %s", response.Code, response.Body)
		}
	}

	failure := entityRequest(handler, "POST", deleteAllURL, "application/json", `{"namespace":"fail","kind":"Item"}`)

	if calls != 4 || failure.Code != http.StatusServiceUnavailable || !strings.Contains(failure.Body.String(), "injected batch failure") {
		t.Fatalf("calls %d, failure %d: %s", calls, failure.Code, failure.Body)
	}
}
