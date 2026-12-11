package api

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/datastore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type editStore struct {
	consoleStore
	get    func(*datastore.Key, *datastore.PropertyList) error
	mutate func() error
}

func (s editStore) Get(_ context.Context, key *datastore.Key, dst interface{}) error {
	return s.get(key, dst.(*datastore.PropertyList))
}

func (s editStore) UpdateEntity(_ context.Context, _ *datastore.Key, _ datastore.PropertyList) error {
	return s.mutate()
}

func entityURL(key *datastore.Key) string {
	return "http://127.0.0.1:8080/api/entity?" + url.Values{
		"namespace": {key.Namespace}, "kind": {key.Kind}, "key": {key.Encode()},
	}.Encode()
}

func entityRequest(handler http.Handler, method, target, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)

	return res
}

func TestEntityKeyScope(t *testing.T) {
	client := editStore{get: func(*datastore.Key, *datastore.PropertyList) error {
		t.Fatal("invalid target reached the datastore")
		return nil
	}}
	handler := NewHandler("127.0.0.1:8080", client)
	key := datastore.IDKey("Item", 9007199254740993, datastore.NameKey("Parent", "ancestor", nil))
	key.Namespace = "sandbox"
	key.Parent.Namespace = key.Namespace

	for _, target := range []string{
		strings.Replace(entityURL(key), "kind=Item", "kind=Other", 1),
		strings.Replace(entityURL(key), "namespace=sandbox", "namespace=other", 1),
		entityURL(datastore.IncompleteKey("Item", nil)),
		entityURL(datastore.NameKey("Item", "child", datastore.IncompleteKey("Parent", nil))),
		"http://127.0.0.1:8080/api/entity?kind=Item&key=!",
		entityURL(key) + "&namespace=sandbox",
	} {
		for _, method := range []string{"GET", "PATCH"} {
			res := entityRequest(handler, method, target, "application/json", "")

			if res.Code != 400 {
				t.Errorf("%s %s returned %d: %s", method, target, res.Code, res.Body)
			}
		}
	}
}

func TestPatchValidation(t *testing.T) {
	client := editStore{
		get: func(_ *datastore.Key, dst *datastore.PropertyList) error {
			*dst = datastore.PropertyList{
				{Name: "integer", Value: int64(7)},
				{Name: "text", Value: "prior"},
				{Name: "bool", Value: false},
				{Name: "array", Value: []any{"item"}},
				{Name: "nonfinite", Value: math.Inf(1)},
			}

			return nil
		},
		mutate: func() error {
			t.Fatal("invalid patch reached mutation")
			return nil
		},
	}
	handler := NewHandler("127.0.0.1:8080", client)
	target := entityURL(datastore.NameKey("Item", "item", nil))

	for _, body := range []string{
		`null`, `{}`, `{"changes":[]}`, `{"changes":[null]}`,
		`{"changes":[{"name":"integer","value":"1"}]} {}`,
		`{"changes":[{"name":"integer","value":"1","extra":true}]}`,
		`{"changes":[{"name":"integer","value":"1"},{"name":"integer","value":"2"}]}`,
		`{"changes":[{"name":"integer","value":"1"},{"name":"absent","value":"2"}]}`,
		`{"changes":[{"name":"integer","value":9007199254740993}]}`,
		`{"changes":[{"name":"integer","value":"9223372036854775808"}]}`,
		`{"changes":[{"name":"text","value":true}]}`,
		`{"changes":[{"name":"bool","value":"true"}]}`,
		`{"changes":[{"name":"text","value":null}]}`,
		`{"changes":[{"name":"array","value":"item"}]}`,
		`{"changes":[{"name":"nonfinite","value":"1"}]}`,
	} {
		res := entityRequest(handler, "PATCH", target, "application/json", body)
		var apiError Error

		if res.Code != 400 || json.Unmarshal(res.Body.Bytes(), &apiError) != nil || apiError.Error.Code != INVALIDARGUMENT {
			t.Errorf("%s returned %d: %s", body, res.Code, res.Body)
		}
	}

	for _, contentType := range []string{"", "text/plain", "application/x-www-form-urlencoded"} {
		res := entityRequest(handler, "PATCH", target, contentType, `{"changes":[{"name":"integer","value":"1"}]}`)

		if res.Code != 400 {
			t.Errorf("Content-Type %q returned %d: %s", contentType, res.Code, res.Body)
		}
	}
}

func TestEntityNotFound(t *testing.T) {
	for _, missingAtUpdate := range []bool{false, true} {
		client := editStore{
			get: func(_ *datastore.Key, dst *datastore.PropertyList) error {
				if !missingAtUpdate {
					return datastore.ErrNoSuchEntity
				}

				*dst = datastore.PropertyList{{Name: "text", Value: "old"}}

				return nil
			},
			mutate: func() error { return status.Error(codes.NotFound, "Entity no longer exists.") },
		}
		method := "GET"

		if missingAtUpdate {
			method = "PATCH"
		}

		handler := NewHandler("127.0.0.1:8080", client)
		res := entityRequest(handler, method, entityURL(datastore.NameKey("Item", "missing", nil)), "application/json",
			`{"changes":[{"name":"text","value":"new"}]}`)

		if res.Code != 404 {
			t.Errorf("%s returned %d: %s", method, res.Code, res.Body)
		}
	}
}

func TestEditedValuePrecision(t *testing.T) {
	for _, test := range []struct {
		old  any
		raw  string
		want any
	}{
		{int64(0), `"-9223372036854775808"`, int64(math.MinInt64)},
		{int64(0), `"9223372036854775807"`, int64(math.MaxInt64)},
		{0.0, `"1.25e-2"`, 0.0125},
		{0.0, `"1e309"`, nil},
		{0.0, `"NaN"`, nil},
		{false, `false`, false},
		{time.Time{}, `"2026-01-01T01:00:00.123456789+01:00"`, time.Date(2026, 1, 1, 0, 0, 0, 123456789, time.UTC)},
		{time.Time{}, `"2026-01-01T01:00:00.1234567890Z"`, nil},
		{time.Time{}, `"2026-01-01T01:00:00+24:00"`, nil},
	} {
		got, err := editedValue(datastore.Property{Value: test.old}, json.RawMessage(test.raw))

		if got != test.want || (err != nil) != (test.want == nil) {
			t.Errorf("edit %T with %s got %v (%v), want %v", test.old, test.raw, got, err, test.want)
		}
	}
}
