package datastore

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	gcdatastore "cloud.google.com/go/datastore"
)

const deleteBatchSize = 500

// Allow room for mutation and request framing under a 4 MiB RPC limit.
const deleteBatchBudget = 3 << 20

func (c *Client) DeleteEntities(ctx context.Context, keys []*gcdatastore.Key) error {
	return deleteBatches(ctx, keys, c.DeleteMulti)
}

func (c *Client) DeleteAllEntities(ctx context.Context, namespace, kind string) error {
	return deleteAll(ctx, namespace, kind, func(ctx context.Context) ([]*gcdatastore.Key, error) {
		query := gcdatastore.NewQuery(kind).Namespace(namespace).KeysOnly().Limit(deleteBatchSize)

		return c.GetAll(ctx, query, nil)
	}, c.DeleteMulti)
}

func deleteAll(ctx context.Context, namespace, kind string, fetch func(context.Context) ([]*gcdatastore.Key, error),
	remove func(context.Context, []*gcdatastore.Key) error,
) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		keys, err := fetch(ctx)

		if err != nil || len(keys) == 0 {
			return err
		}

		for _, key := range keys {
			if key == nil || key.Namespace != namespace || key.Kind != kind || key.Incomplete() {
				return errors.New("emulator returned a key outside the deletion scope or an incomplete key")
			}
		}

		if err := deleteBatches(ctx, keys, remove); err != nil {
			return err
		}
	}
}

func deleteBatches(ctx context.Context, keys []*gcdatastore.Key, remove func(context.Context, []*gcdatastore.Key) error) error {
	for len(keys) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}

		count, size := 0, 0
		seen := make(map[string]bool)

		for count < min(len(keys), deleteBatchSize) {
			// Base64 is larger than the serialized key. Add space for mutation framing.
			size += len(keys[count].Encode()) + 32

			if size > deleteBatchBudget {
				break
			}

			// The SDK deduplicates by a delimited string that can collide for
			// distinct paths, or for a numeric ID and the same string name.
			signature := sdkDeleteKey(keys[count])

			if seen[signature] {
				break
			}

			seen[signature] = true
			count++
		}

		if count == 0 {
			return errors.New("key exceeds the deletion batch size limit")
		}

		if err := remove(ctx, keys[:count]); err != nil {
			return err
		}

		keys = keys[count:]
	}

	return nil
}

// Match DeleteMulti's deduplication so colliding keys go to separate commits.
// Run TestEmulatorDeletes when updating the Datastore SDK.
func sdkDeleteKey(key *gcdatastore.Key) string {
	var path []*gcdatastore.Key

	for part := key; part != nil; part = part.Parent {
		path = append(path, part)
	}

	var signature strings.Builder

	for _, part := range slices.Backward(path) {
		signature.WriteByte('/')
		signature.WriteString(part.Kind)
		signature.WriteByte(',')
		name := part.Name

		if name == "" {
			name = strconv.FormatInt(part.ID, 10)
		}

		signature.WriteString(name)

		if part.Namespace != "" {
			signature.WriteByte(',')
			signature.WriteString(part.Namespace)
		}
	}

	return signature.String()
}

func (c *Client) DeleteMatchingEntities(ctx context.Context, opts ListOptions) error {
	if len(opts.Filters) == 0 || opts.Kind == "" {
		return errors.New("Matching deletion requires a kind and filters.")
	}

	query := entityQuery(opts).KeysOnly().Limit(deleteBatchSize)

	return deleteAll(ctx, opts.Namespace, opts.Kind, func(ctx context.Context) ([]*gcdatastore.Key, error) {
		return c.GetAll(ctx, query, nil)
	}, c.DeleteMulti)
}
