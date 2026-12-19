package api

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	store "datastore-console/backend/datastore"

	"cloud.google.com/go/datastore"
)

func TestEmulatorLists(t *testing.T) {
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

	handler := NewHandler("127.0.0.1:8080", client)
	namespace := "phase2-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	defaultKey := datastore.NameKey("Phase2Default-"+namespace, "name", nil)
	const kind = "Phase2Item"
	const firstID = int64(9007199254740993)
	parent := datastore.NameKey("Parent", "ancestor", nil)
	parent.Namespace = namespace

	keys := make([]*datastore.Key, 201)
	rows := make([]datastore.PropertyList, len(keys))

	for i := range keys {
		keys[i] = datastore.IDKey(kind, firstID+int64(i), parent)
		keys[i].Namespace = namespace
		rows[i] = datastore.PropertyList{
			{Name: "unindexed", Value: "text", NoIndex: true},
		}

		if i < 200 {
			rows[i] = append(rows[i], datastore.Property{Name: "-rank", Value: int64(i)})
		}
	}

	rows[0] = append(rows[0],
		datastore.Property{Name: "array", Value: []any{int64(firstID), "item", nil}, NoIndex: true},
		datastore.Property{Name: "embedded", Value: &datastore.Entity{
			Properties: []datastore.Property{{Name: "blob", Value: []byte{1, 2, 3}, NoIndex: true}},
		}, NoIndex: true},
		datastore.Property{Name: "key", Value: parent},
		datastore.Property{Name: "nonfinite", Value: math.Inf(1)},
	)

	named := datastore.NameKey("Phase2Other", "name", nil)
	named.Namespace = namespace
	keys = append(keys, named, defaultKey)
	rows = append(rows, datastore.PropertyList{}, datastore.PropertyList{})

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := client.DeleteMulti(cleanupCtx, keys); err != nil {
			t.Error(err)
		}
	})

	if _, err := client.PutMulti(ctx, keys, rows); err != nil {
		t.Fatal(err)
	}

	var namespaces Namespaces
	readQueryJSON(t, handler, "/api/namespaces", nil, &namespaces)

	if len(namespaces.Namespaces) == 0 || namespaces.Namespaces[0] != "" ||
		!slices.Contains(namespaces.Namespaces, namespace) {
		t.Fatalf("unexpected namespaces: %v", namespaces.Namespaces)
	}

	var defaultKinds Kinds
	readQueryJSON(t, handler, "/api/kinds", nil, &defaultKinds)

	if !slices.Contains(defaultKinds.Kinds, defaultKey.Kind) || slices.Contains(defaultKinds.Kinds, kind) {
		t.Fatalf("unexpected default namespace kinds: %v", defaultKinds.Kinds)
	}

	var defaultPage EntityPage
	readQueryJSON(t, handler, "/api/entities", url.Values{"kind": {defaultKey.Kind}}, &defaultPage)

	if len(defaultPage.Entities) != 1 || defaultPage.Entities[0].Key != defaultKey.Encode() {
		t.Fatalf("unexpected default namespace entities: %+v", defaultPage)
	}

	params := url.Values{"namespace": {namespace}}
	var kinds Kinds
	readQueryJSON(t, handler, "/api/kinds", params, &kinds)

	if !slices.Equal(kinds.Kinds, []string{kind, named.Kind}) {
		t.Fatalf("unexpected kinds: %v", kinds.Kinds)
	}

	params.Set("kind", named.Kind)
	var namedPage EntityPage
	readQueryJSON(t, handler, "/api/entities", params, &namedPage)

	if len(namedPage.Entities) != 1 || namedPage.Entities[0].Key != named.Encode() ||
		namedPage.Entities[0].Properties == nil {
		t.Fatalf("unexpected named entity page: %+v", namedPage)
	}

	params.Set("kind", kind)

	for _, limit := range []string{"25", "50", "100", "200"} {
		t.Run("page size "+limit, func(t *testing.T) {
			params := url.Values{"kind": {kind}, "namespace": {namespace}, "limit": {limit}}
			var first EntityPage
			readQueryJSON(t, handler, "/api/entities", params, &first)
			size, _ := strconv.Atoi(limit)

			if len(first.Entities) != size || !first.HasNext || first.NextCursor == nil {
				t.Fatalf("first page: count=%d hasNext=%v cursor=%v", len(first.Entities), first.HasNext, first.NextCursor)
			}

			if first.Entities[0].Key != keys[0].Encode() {
				t.Fatal("default order did not start with the first key")
			}

			params.Set("cursor", *first.NextCursor)
			var following EntityPage
			readQueryJSON(t, handler, "/api/entities", params, &following)

			if len(following.Entities) == 0 || following.Entities[0].Key != keys[size].Encode() {
				t.Fatal("next page skipped or repeated an entity")
			}

			if following.HasNext {
				if following.NextCursor == nil {
					t.Fatal("missing third page cursor")
				}

				params.Set("cursor", *following.NextCursor)
				var third EntityPage
				readQueryJSON(t, handler, "/api/entities", params, &third)

				if len(third.Entities) == 0 || third.Entities[0].Key != keys[2*size].Encode() {
					t.Fatal("unexpected third page")
				}

				params.Set("cursor", *first.NextCursor)
				var secondAgain EntityPage
				readQueryJSON(t, handler, "/api/entities", params, &secondAgain)

				if !slices.EqualFunc(following.Entities, secondAgain.Entities, func(a, b Entity) bool {
					return a.Key == b.Key
				}) {
					t.Fatal("reloading the second page returned different keys")
				}
			}

			params.Del("cursor")
			var previous EntityPage
			readQueryJSON(t, handler, "/api/entities", params, &previous)

			if len(previous.Entities) != size || previous.Entities[size-1].Key != first.Entities[size-1].Key {
				t.Fatal("previous page differs from the original page")
			}

			// With one entity missing the sort property there are exactly 200
			// results, including a full last page for every supported size.
			params.Set("sort", "-rank")
			params.Set("direction", "desc")
			count := 0

			for {
				var page EntityPage
				readQueryJSON(t, handler, "/api/entities", params, &page)

				if len(page.Entities) != size {
					t.Fatalf("sorted page contains %d entities, want %d", len(page.Entities), size)
				}

				for _, entity := range page.Entities {
					if count >= 200 || entity.Key != keys[199-count].Encode() {
						t.Fatalf("unexpected key at descending offset %d", count)
					}

					count++
				}

				if !page.HasNext {
					if count != 200 || page.NextCursor != nil {
						t.Fatalf("last page: count=%d cursor=%v", count, page.NextCursor)
					}

					break
				}

				if count >= 200 || page.NextCursor == nil {
					t.Fatal("unexpected next page")
				}

				params.Set("cursor", *page.NextCursor)
			}

		})
	}

	params.Set("limit", "200")
	params.Set("sort", "-rank")
	var ascending EntityPage
	readQueryJSON(t, handler, "/api/entities", params, &ascending)

	if len(ascending.Entities) != 200 || ascending.HasNext || ascending.NextCursor != nil ||
		ascending.Entities[0].Key != keys[0].Encode() || ascending.Entities[199].Key != keys[199].Encode() {
		t.Fatal("unexpected ascending page")
	}

	entity := ascending.Entities[0]

	if len(entity.KeyPath) != 2 {
		t.Fatalf("unexpected key path: %+v", entity.KeyPath)
	}

	ancestor, ancestorErr := entity.KeyPath[0].AsKeyPathElement1()
	leaf, leafErr := entity.KeyPath[1].AsKeyPathElement0()

	if ancestorErr != nil || leafErr != nil || ancestor.Name != parent.Name ||
		leaf.Id != strconv.FormatInt(firstID, 10) {
		t.Fatalf("unexpected key path: %+v / %+v", ancestor, leaf)
	}

	wantTypes := map[string]PropertyType{
		"unindexed": PropertyTypeString, "array": PropertyTypeArray, "embedded": PropertyTypeEmbeddedEntity,
		"key": PropertyTypeKey, "nonfinite": PropertyTypeDouble, "-rank": PropertyTypeInteger,
	}

	for _, property := range entity.Properties {
		if wantTypes[property.Name] != property.Type {
			t.Fatalf("unexpected property: %+v", property)
		}

		delete(wantTypes, property.Name)

		if property.Name == "unindexed" && property.Indexed ||
			property.Name == "nonfinite" && (property.Editable || property.Value != "+Inf") {
			t.Fatalf("unexpected property flags or value: %+v", property)
		}
	}

	if len(wantTypes) != 0 {
		t.Fatalf("missing properties: %v", wantTypes)
	}

	params.Set("sort", "unindexed")
	assertEmptyPage(t, handler, params)

	params.Del("sort")
	params.Set("kind", "Absent")
	assertEmptyPage(t, handler, params)
}

func assertEmptyPage(t *testing.T, handler http.Handler, params url.Values) {
	t.Helper()

	var result EntityPage
	readQueryJSON(t, handler, "/api/entities", params, &result)

	if result.Entities == nil || len(result.Entities) != 0 || result.HasNext || result.NextCursor != nil {
		t.Fatalf("unexpected empty page: %+v", result)
	}
}

func readQueryJSON(t *testing.T, handler http.Handler, path string, params url.Values, dest any) {
	t.Helper()

	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+path+"?"+params.Encode(), nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("%s: status %d: %s", request.URL, response.Code, response.Body)
	}

	if err := json.Unmarshal(response.Body.Bytes(), dest); err != nil {
		t.Fatal(err)
	}
}
