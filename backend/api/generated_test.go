package api

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestGeneratedEntityPage(t *testing.T) {
	for _, tc := range []struct {
		name string
		page EntityPage
		want string
	}{
		{"last", EntityPage{Entities: []Entity{}}, `{"entities":[],"hasNext":false,"nextCursor":null}`},
		{"next", EntityPage{Entities: []Entity{}, HasNext: true, NextCursor: new("cursor")}, `{"entities":[],"hasNext":true,"nextCursor":"cursor"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := json.Marshal(tc.page)

			if err != nil || string(got) != tc.want {
				t.Fatalf("marshal = %s, %v; want %s", got, err, tc.want)
			}
		})
	}
}

func TestGeneratedJSONValues(t *testing.T) {
	assertJSONRoundTrip(t, &Change{}, `{"name":"count","value":"9223372036854775807"}`)
	assertJSONRoundTrip(t, &Change{}, `{"name":"enabled","value":false}`)
	assertJSONRoundTrip(t, &KeyPathElement{}, `{"kind":"Child","id":"9007199254740993"}`)
	assertJSONRoundTrip(t, &KeyPathElement{}, `{"kind":"Parent","name":"ancestor"}`)
	assertJSONRoundTrip(t, &Property{}, `{"editable":false,"indexed":false,"name":"array","type":"Array","value":[{"type":"Integer","value":"9007199254740993"},{"type":"Boolean","value":true},{"type":"Null","value":null}]}`)
	assertJSONRoundTrip(t, &Property{}, `{"editable":false,"indexed":false,"name":"empty","type":"Null","value":null}`)
}

func TestGeneratedDeleteAllRequest(t *testing.T) {
	assertJSONRoundTrip(t, &DeleteAllEntitiesJSONRequestBody{}, `{"kind":"Child","namespace":""}`)
	assertJSONRoundTrip(t, &DeleteAllEntitiesJSONRequestBody{}, `{"kind":"Child","namespace":"phase-zero"}`)
}

func assertJSONRoundTrip(t *testing.T, dst any, want string) {
	t.Helper()

	if err := json.Unmarshal([]byte(want), dst); err != nil {
		t.Fatalf("unmarshal %s: %v", want, err)
	}

	got, err := json.Marshal(dst)

	if err != nil {
		t.Fatal(err)
	}

	// Normalize object member order before comparison.
	var expected, actual any

	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}

	if err := json.Unmarshal(got, &actual); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("round trip = %s; want %s", got, want)
	}
}
