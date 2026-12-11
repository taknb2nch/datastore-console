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
		{[]any{nil, int64(3)}, PropertyTypeArray, false, `[{"type":"Null","value":null},{"type":"Integer","value":"3"}]`},
		{&datastore.Entity{Properties: []datastore.Property{{Name: "text", Value: "value", NoIndex: true}}},
			PropertyTypeEmbeddedEntity, false, `{"properties":[{"editable":false,"indexed":false,"name":"text","type":"String","value":"value"}]}`},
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
