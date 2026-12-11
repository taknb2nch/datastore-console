package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	store "datastore-console/backend/datastore"

	"cloud.google.com/go/datastore"
)

func TestEmulatorDeletes(t *testing.T) {
	host := os.Getenv("TEST_DATASTORE_EMULATOR_HOST")

	if host == "" {
		t.Skip("set TEST_DATASTORE_EMULATOR_HOST to run the emulator integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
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

	namespace := "phase5-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	parent := datastore.NameKey("Parent", strings.Repeat("x", 1400), nil)
	parent.Namespace = namespace
	const kind = "DeleteItem"
	keys := make([]*datastore.Key, 504)

	for index := range keys {
		keys[index] = datastore.IDKey(kind, int64(index+1), parent)
		keys[index].Namespace = namespace
	}

	// These two keys share the SDK's deletion deduplication string.
	keys[2] = datastore.NameKey(kind, "2", parent)
	keys[2].Namespace = namespace

	otherKind := datastore.NameKey("OtherItem", "keep", nil)
	otherKind.Namespace = namespace
	otherNamespace := datastore.NameKey(kind, "keep", nil)
	otherNamespace.Namespace = namespace + "-other"
	defaultKey := datastore.NameKey("Phase5Default-"+namespace, "remove", nil)
	all := append(keys, otherKind, otherNamespace, defaultKey)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := client.DeleteEntities(ctx, all); err != nil {
			t.Error(err)
		}
	})

	for start := 0; start < len(all); start += 100 {
		batch := all[start:min(start+100, len(all))]
		rows := make([]datastore.PropertyList, len(batch))

		if _, err := client.PutMulti(ctx, batch, rows); err != nil {
			t.Fatal(err)
		}
	}

	handler := NewHandler("127.0.0.1:8080", client)
	remove := func(method, target, body string) {
		t.Helper()
		response := entityRequest(handler, method, target, "application/json", body)

		if response.Code != http.StatusNoContent {
			t.Fatalf("delete %s: %d %s", target, response.Code, response.Body)
		}
	}

	assertMissing := func(key *datastore.Key) {
		t.Helper()

		if err := client.Get(ctx, key, new(datastore.PropertyList)); !errors.Is(err, datastore.ErrNoSuchEntity) {
			t.Fatalf("expected deleted key %s: %v", key, err)
		}
	}

	remove("DELETE", entityURL(keys[0]), "")
	assertMissing(keys[0])
	remove("POST", deleteSelectedURL+"?kind="+kind+"&namespace="+namespace, deleteKeysBody(t, keys[1], keys[2], keys[1]))
	assertMissing(keys[1])
	assertMissing(keys[2])

	before, err := client.Count(ctx, datastore.NewQuery(kind).Namespace(namespace))

	if err != nil || before != 501 {
		t.Fatalf("expected 501 remaining entities: %d, %v", before, err)
	}

	remove("POST", deleteAllURL, `{"namespace":"`+namespace+`","kind":"`+kind+`"}`)
	remove("POST", deleteAllURL, `{"namespace":"","kind":"`+defaultKey.Kind+`"}`)
	assertMissing(defaultKey)

	remaining, err := client.Count(ctx, datastore.NewQuery(kind).Namespace(namespace))

	if err != nil || remaining != 0 {
		t.Fatalf("expected an empty kind: %d, %v", remaining, err)
	}

	for _, key := range []*datastore.Key{otherKind, otherNamespace} {
		if err := client.Get(ctx, key, new(datastore.PropertyList)); err != nil {
			t.Fatalf("expected out-of-scope key to remain: %v", err)
		}
	}
}
