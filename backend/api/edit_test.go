package api

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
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
	mutate func(*datastore.Key, datastore.PropertyList, []string) error
}

func (s editStore) Get(_ context.Context, key *datastore.Key, dst interface{}) error {
	return s.get(key, dst.(*datastore.PropertyList))
}

func (s editStore) UpdateEntity(_ context.Context, key *datastore.Key, properties datastore.PropertyList, names []string) error {
	return s.mutate(key, properties, names)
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
				{Name: "blob", Value: []any{[]byte{1}}},
				{Name: "nonfinite", Value: math.Inf(1)},
			}

			return nil
		},
		mutate: func(*datastore.Key, datastore.PropertyList, []string) error {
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
		`{"changes":[{"name":"array","value":"[]"}]}`,
		`{"changes":[{"name":"blob","value":"[[\"Blob\",\"Ag==\"]]"}]}`,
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
			mutate: func(*datastore.Key, datastore.PropertyList, []string) error {
				return status.Error(codes.NotFound, "Entity no longer exists.")
			},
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
		{time.Time{}, `"2026-01-01T01:00:00.123456000+01:00"`, time.Date(2026, 1, 1, 0, 0, 0, 123456000, time.UTC)},
		{time.Time{}, `"2026-01-01T01:00:00.123456789+01:00"`, nil},
		{time.Time{}, `"2026-01-01T01:00:00.1234567890Z"`, nil},
		{time.Time{}, `"2026-01-01T01:00:00+24:00"`, nil},
		{time.Time{}, `"0001-01-01T00:00:00Z"`, time.Time{}},
		{time.Time{}, `"0001-01-01T00:00:00+01:00"`, nil},
		{time.Time{}, `"9999-12-31T23:59:59-01:00"`, nil},
	} {
		got, err := editedValue(datastore.Property{Value: test.old}, json.RawMessage(test.raw))

		if got != test.want || (err != nil) != (test.want == nil) {
			t.Errorf("edit %T with %s got %v (%v), want %v", test.old, test.raw, got, err, test.want)
		}
	}
}

func TestPatchEntityPreservesProperties(t *testing.T) {
	key := datastore.NameKey("Item", "target", nil)
	handler := NewHandler("127.0.0.1:8080", editStore{
		get: func(_ *datastore.Key, dst *datastore.PropertyList) error {
			*dst = datastore.PropertyList{
				{Name: "count", Value: int64(1), NoIndex: true},
				{Name: "array", Value: []any{"untouched", int64(2)}, NoIndex: true},
			}

			return nil
		},
		mutate: func(gotKey *datastore.Key, properties datastore.PropertyList, names []string) error {
			want := datastore.PropertyList{
				{Name: "count", Value: int64(9007199254740993), NoIndex: true},
				{Name: "array", Value: []any{"untouched", int64(2)}, NoIndex: true},
			}

			if !key.Equal(gotKey) || !reflect.DeepEqual(properties, want) || !reflect.DeepEqual(names, []string{"count"}) {
				t.Fatalf("unexpected update: %v, %+v, %v", gotKey, properties, names)
			}

			return nil
		},
	})
	res := entityRequest(handler, "PATCH", entityURL(key), "application/json", `{"changes":[{"name":"count","value":"9007199254740993"}]}`)
	var entity Entity

	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &entity) != nil || entity.Key != key.Encode() ||
		len(entity.Properties) != 2 || entity.Properties[0].Value != "9007199254740993" || entity.Properties[0].Indexed {
		t.Fatalf("PATCH returned %d: %s", res.Code, res.Body)
	}
}

func TestPatchEntityRejectsForeignAuthority(t *testing.T) {
	handler := NewHandler("127.0.0.1:8080", editStore{})
	target := entityURL(datastore.NameKey("Item", "target", nil))

	for _, authority := range []struct{ host, origin string }{
		{"other.example:8080", ""},
		{"127.0.0.1:8080", "http://other.example:8080"},
	} {
		req := httptest.NewRequest("PATCH", target, strings.NewReader(`{"changes":[{"name":"count","value":"1"}]}`))
		req.Host = authority.host
		req.Header.Set("Content-Type", "application/json")

		if authority.origin != "" {
			req.Header.Set("Origin", authority.origin)
		}

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)

		if res.Code != 400 {
			t.Errorf("PATCH from %+v returned %d: %s", authority, res.Code, res.Body)
		}
	}
}

func TestPatchEntityRejectsMetadataKind(t *testing.T) {
	handler := NewHandler("127.0.0.1:8080", editStore{})
	target := entityURL(datastore.NameKey("__kind__", "Item", nil))
	res := entityRequest(handler, "PATCH", target, "application/json", `{"changes":[{"name":"count","value":"1"}]}`)

	if res.Code != 400 {
		t.Fatalf("PATCH for metadata returned %d: %s", res.Code, res.Body)
	}
}

func TestEditedStringSize(t *testing.T) {
	for _, test := range []struct {
		name    string
		value   string
		noIndex bool
		valid   bool
	}{
		{"indexed limit in bytes", strings.Repeat("界", 500), false, true},
		{"indexed above limit", strings.Repeat("界", 500) + ".", false, false},
		{"unindexed limit", strings.Repeat("x", 1_000_000), true, true},
		{"unindexed above limit", strings.Repeat("x", 1_000_001), true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw, err := json.Marshal(test.value)

			if err != nil {
				t.Fatal(err)
			}

			value, err := editedValue(datastore.Property{Value: "", NoIndex: test.noIndex}, raw)

			if (err == nil) != test.valid || (test.valid && value != test.value) {
				t.Fatalf("unexpected result for a %d byte string: %v", len(test.value), err)
			}
		})
	}
}
