package datastore

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	gcdatastore "cloud.google.com/go/datastore"
)

func TestDeleteAllStopsAfterPartialFailure(t *testing.T) {
	keys := make([]*gcdatastore.Key, 501)

	for index := range keys {
		keys[index] = gcdatastore.IDKey("Item", int64(index+1), nil)
	}

	var batches []int
	failure := errors.New("injected second batch failure")
	fetches := 0
	err := deleteAll(context.Background(), "", "Item", func(context.Context) ([]*gcdatastore.Key, error) {
		fetches++

		return keys[:min(len(keys), deleteBatchSize)], nil
	}, func(_ context.Context, batch []*gcdatastore.Key) error {
		batches = append(batches, len(batch))

		if len(batches) == 2 {
			return failure
		}

		keys = keys[len(batch):]

		return nil
	})

	if !errors.Is(err, failure) || !reflect.DeepEqual(batches, []int{500, 1}) || fetches != 2 ||
		len(keys) != 1 || keys[0].ID != 501 {
		t.Fatalf("batches %v, fetches %d, remaining %v, error %v", batches, fetches, keys, err)
	}
}

func TestDeleteAllRejectsOutOfScopeKeys(t *testing.T) {
	err := deleteAll(context.Background(), "target", "Item", func(context.Context) ([]*gcdatastore.Key, error) {
		return []*gcdatastore.Key{gcdatastore.IDKey("Item", 1, nil)}, nil
	}, func(context.Context, []*gcdatastore.Key) error {
		t.Fatal("out-of-scope key reached delete")
		return nil
	})

	if err == nil {
		t.Fatal("expected an error for the wrong namespace")
	}
}

func TestDeleteBatchesHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	keys := []*gcdatastore.Key{gcdatastore.IDKey("Item", 1, nil), gcdatastore.NameKey("Item", "1", nil)}
	calls := 0

	err := deleteBatches(ctx, keys, func(_ context.Context, batch []*gcdatastore.Key) error {
		calls++
		cancel()

		if len(batch) != 1 || batch[0] != keys[0] {
			t.Fatal("SDK would deduplicate two distinct keys in this batch")
		}

		return nil
	})

	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("calls %d, error %v", calls, err)
	}
}

func TestDeleteBatchesLimitsRequestSize(t *testing.T) {
	keys := make([]*gcdatastore.Key, 500)
	parent := gcdatastore.NameKey(strings.Repeat("K", 1000), strings.Repeat("n", 1000), nil)
	parent = gcdatastore.NameKey(strings.Repeat("K", 1000), strings.Repeat("n", 1000), parent)

	for index := range keys {
		keys[index] = gcdatastore.IDKey(strings.Repeat("K", 1000), int64(index+1), parent)
	}

	var batches int
	var total int
	err := deleteBatches(context.Background(), keys, func(_ context.Context, batch []*gcdatastore.Key) error {
		batches++
		total += len(batch)
		size := 0

		for _, key := range batch {
			size += len(key.Encode()) + 32
		}

		if size > deleteBatchBudget {
			t.Errorf("batch size %d exceeds budget", size)
		}

		return nil
	})

	if err != nil || batches < 2 || total != len(keys) {
		t.Fatalf("batches %d, total %d, error %v", batches, total, err)
	}
}
