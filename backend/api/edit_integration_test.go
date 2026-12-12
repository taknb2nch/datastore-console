package api

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	store "datastore-console/backend/datastore"

	"cloud.google.com/go/datastore"
)

func TestEmulatorEdit(t *testing.T) {
	host := os.Getenv("TEST_DATASTORE_EMULATOR_HOST")

	if host == "" {
		t.Skip("set TEST_DATASTORE_EMULATOR_HOST to run the emulator integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client, err := store.NewClient(ctx, host, "datastore-console-test")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})

	key := datastore.IDKey("EditItem", 9007199254740993, datastore.NameKey("Parent", "ancestor", nil))
	key.Namespace = "phase4-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	key.Parent.Namespace = key.Namespace
	initial := datastore.PropertyList{
		{Name: "nested", Value: &datastore.Entity{Key: key.Parent, Properties: []datastore.Property{
			{Name: "values", NoIndex: true, Value: []any{int64(1), time.Date(2026, 1, 1, 0, 0, 0, 123456000, time.UTC), 2.5}},
		}}},
		{Name: "label", Value: "before", NoIndex: true},
		{Name: "dotted.property", Value: int64(5)},
		{Name: "path\\`", Value: "before"},
		{Name: "double", Value: 2.5},
		{Name: "boolean", Value: true},
		{Name: "timestamp", Value: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		{Name: "array", Value: []any{int64(9007199254740993), "item", nil}, NoIndex: true},
		{Name: "embedded", Value: &datastore.Entity{
			Properties: []datastore.Property{{Name: "blob", Value: []byte{1, 2, 3}, NoIndex: true}},
		}, NoIndex: true},
		{Name: "parent", Value: key.Parent},
		{Name: "null", Value: nil},
	}

	if _, err := client.Put(ctx, key, &initial); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := client.Delete(ctx, key); err != nil {
			t.Error(err)
		}
	})

	handler := NewHandler("127.0.0.1:8080", client)
	target := entityURL(key)
	read := func(method, body string) Entity {
		t.Helper()
		res := entityRequest(handler, method, target, "application/json; charset=utf-8", body)
		var entity Entity

		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &entity) != nil {
			t.Fatalf("%s: %d %s", method, res.Code, res.Body)
		}

		return entity
	}

	before := read("GET", "")
	saved := read("PATCH", `{"changes":[{"name":"label","value":"after"},
		{"name":"dotted.property","value":"9223372036854775807"},{"name":"double","value":"1.25e-2"},
		{"name":"path\\\u0060","value":"after"},
		{"name":"boolean","value":false},{"name":"timestamp","value":"2026-01-01T01:00:00.123456000+01:00"}]}`)
	after := read("GET", "")

	if after.Key != before.Key || !reflect.DeepEqual(after.KeyPath, before.KeyPath) || len(after.Properties) != len(initial) {
		t.Fatalf("entity identity or property count changed: %+v", after)
	}

	want := map[string]any{
		"label": "after", "dotted.property": "9223372036854775807", "double": "0.0125", "path\\`": "after",
		"boolean": false, "timestamp": "2026-01-01T00:00:00.123456Z",
	}
	prior := make(map[string]Property)

	for _, property := range before.Properties {
		if value, ok := want[property.Name]; ok {
			property.Value = value
		}

		prior[property.Name] = property
	}

	for _, entity := range []Entity{saved, after} {
		for _, property := range entity.Properties {
			if !reflect.DeepEqual(property, prior[property.Name]) {
				t.Errorf("property %q: got %+v, want %+v", property.Name, property, prior[property.Name])
			}
		}
	}

	// A different value outside the mask makes a full-entity replacement observable.
	payload := append(datastore.PropertyList(nil), initial...)
	payload[1].Value = "masked update"

	if err := client.UpdateEntity(ctx, key, payload, []string{"label"}); err != nil {
		t.Fatal(err)
	}

	prior["label"] = Property{Name: "label", Type: PropertyTypeString, Value: "masked update", Editable: true}

	for _, property := range read("GET", "").Properties {
		if !reflect.DeepEqual(property, prior[property.Name]) {
			t.Errorf("masked update changed property %q: got %+v, want %+v", property.Name, property, prior[property.Name])
		}
	}

	res := entityRequest(handler, "PATCH", target, "application/json", `{"changes":[{"name":"label","value":false}]}`)

	if res.Code != 400 || !strings.Contains(res.Body.String(), "Expected a String") {
		t.Fatalf("invalid edit returned %d: %s", res.Code, res.Body)
	}

	read("PATCH", `{"changes":[{"name":"nested","value":"[[\"values\",\"Array\",[[\"Integer\",\"9223372036854775807\"],[\"Timestamp\",\"2026-01-01T00:00:00.123456Z\"],[\"Double\",\"2.5\"]]]]"}]}`)

	var stored datastore.PropertyList

	if err := client.Get(ctx, key, &stored); err != nil {
		t.Fatal(err)
	}

	for _, property := range stored {
		if property.Name != "nested" {
			continue
		}

		nested := property.Value.(*datastore.Entity)
		want := initial[0].Value.(*datastore.Entity)
		want.Properties[0].Value.([]any)[0] = int64(9223372036854775807)

		if !nested.Key.Equal(want.Key) || !reflect.DeepEqual(nested.Properties, want.Properties) {
			t.Fatalf("nested attributes changed: %+v, want %+v", nested, want)
		}

		return
	}

	t.Fatal("nested property missing")
}
