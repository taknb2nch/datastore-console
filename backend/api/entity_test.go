package api

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"cloud.google.com/go/datastore"
)

func TestEncodeValue(t *testing.T) {
	key := datastore.NameKey("Item", "example", nil)
	key.Namespace = "test"

	for _, tt := range []struct {
		value    any
		kind     PropertyType
		editable bool
		json     string
	}{
		{nil, PropertyTypeNull, false, "null"},
		{"text", PropertyTypeString, true, `"text"`},
		{int64(math.MinInt64), PropertyTypeInteger, true, `"-9223372036854775808"`},
		{int64(math.MaxInt64), PropertyTypeInteger, true, `"9223372036854775807"`},
		{1.2345678901234567, PropertyTypeDouble, true, `"1.2345678901234567"`},
		{1e21, PropertyTypeDouble, true, `"1e+21"`},
		{math.Copysign(0, -1), PropertyTypeDouble, true, `"-0"`},
		{math.NaN(), PropertyTypeDouble, false, `"NaN"`},
		{true, PropertyTypeBoolean, true, "true"},
		{time.Unix(0, 123456789).In(time.FixedZone("UTC+9", 9*60*60)), PropertyTypeTimestamp, true, `"1970-01-01T00:00:00.123456789Z"`},
		{[]byte{}, PropertyTypeBlob, false, `""`},
		{[]byte{255}, PropertyTypeBlob, false, `"/w=="`},
		{datastore.GeoPoint{Lat: 1.25, Lng: -1.5}, PropertyTypeGeoPoint, false, `{"latitude":1.25,"longitude":-1.5}`},
		{key, PropertyTypeKey, false, `{"key":"` + key.Encode() + `","keyPath":[{"kind":"Item","name":"example"}],"namespace":"test"}`},
		{[]any{}, PropertyTypeArray, false, `[]`},
		{[]any{nil, int64(3)}, PropertyTypeArray, true, `[{"type":"Null","value":null},{"type":"Integer","value":"3"}]`},
		{&datastore.Entity{Properties: []datastore.Property{{Name: "text", Value: "value", NoIndex: true}}},
			PropertyTypeEmbeddedEntity, true, `{"properties":[{"editable":true,"indexed":false,"name":"text","type":"String","value":"value"}]}`},
	} {
		kind, value, editable, err := encodeValue(tt.value)

		if err != nil {
			t.Fatal(err)
		}

		encoded, err := json.Marshal(value)

		if err != nil || kind != tt.kind || editable != tt.editable || string(encoded) != tt.json {
			t.Errorf("value %T: type %q, editable %v, JSON %s, error %v", tt.value, kind, editable, encoded, err)
		}
	}
}

func TestEditNested(t *testing.T) {
	key := datastore.NameKey("Item", "original", nil)
	original := &datastore.Entity{Key: key, Properties: []datastore.Property{
		{Name: "id", Value: int64(1), NoIndex: true},
		{Name: "empty", Value: nil},
	}}
	property := datastore.Property{Value: []any{original}}
	edit := func(input string) (any, error) {
		raw, _ := json.Marshal(input)

		return editedValue(property, raw)
	}

	for _, bad := range []string{
		"[", "null", "[]",
		`[["EmbeddedEntity",[["id","Integer","2"],["id","Integer","3"]]]]`,
		`[["EmbeddedEntity",[["id","Double","2"],["empty","Null",null]]]]`,
		`[["EmbeddedEntity",[["id","Integer","2"],["empty","Null",true]]]]`,
		`[["EmbeddedEntity",[["id","Integer",2],["empty","Null",null]]]]`,
	} {
		if _, err := edit(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}

	result, err := edit(`[["EmbeddedEntity",[["empty","Null",null],["id","Integer","9223372036854775807"]]]]`)

	if err != nil {
		t.Fatal(err)
	}

	entity := result.([]any)[0].(*datastore.Entity)

	if entity.Key != key || !entity.Properties[0].NoIndex || entity.Properties[0].Value != int64(math.MaxInt64) || original.Properties[0].Value != int64(1) {
		t.Fatalf("unexpected edit: %+v", entity)
	}
}
