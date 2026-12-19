package datastore

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"

	gcdatastore "cloud.google.com/go/datastore"
	"google.golang.org/api/iterator"
)

func (c *Client) ListNamespaces(ctx context.Context) ([]string, error) {
	namespaces := []string{""}
	it := c.Run(ctx, gcdatastore.NewQuery("__namespace__").KeysOnly())

	for {
		key, err := it.Next(nil)

		if errors.Is(err, iterator.Done) {
			break
		}

		if err != nil {
			return nil, err
		}

		// The default namespace is represented by a numeric metadata key.
		if key.Name != "" {
			namespaces = append(namespaces, key.Name)
		}
	}

	sort.Strings(namespaces)

	return namespaces, nil
}

func (c *Client) ListKinds(ctx context.Context, namespace string) ([]string, error) {
	kinds := []string{}
	it := c.Run(ctx, gcdatastore.NewQuery("__kind__").Namespace(namespace).KeysOnly())

	for {
		key, err := it.Next(nil)

		if errors.Is(err, iterator.Done) {
			break
		}

		if err != nil {
			return nil, err
		}

		if key.Name == "" || strings.HasPrefix(key.Name, "__") {
			continue
		}

		// The Firestore emulator's kind metadata can include kinds from
		// other namespaces and kinds that have become empty.
		query := gcdatastore.NewQuery(key.Name).Namespace(namespace).KeysOnly().Limit(1)
		_, err = c.Run(ctx, query).Next(nil)

		if errors.Is(err, iterator.Done) {
			continue
		}

		if err != nil {
			return nil, err
		}

		kinds = append(kinds, key.Name)
	}

	sort.Strings(kinds)

	return kinds, nil
}

type ListOptions struct {
	Namespace  string
	Kind       string
	Limit      int
	Cursor     gcdatastore.Cursor
	AfterKey   *gcdatastore.Key
	Sort       string
	Descending bool
	Filters    []gcdatastore.PropertyFilter
}

func entityQuery(opts ListOptions) *gcdatastore.Query {
	query := gcdatastore.NewQuery(opts.Kind).Namespace(opts.Namespace)

	for _, filter := range opts.Filters {
		query = query.FilterEntity(filter)
	}

	order := strconv.Quote(opts.Sort)

	if opts.Descending {
		order = "-" + order
	}

	return query.Order(order)
}

func (c *Client) ListEntities(ctx context.Context, opts ListOptions) ([]gcdatastore.Entity, *string, error) {
	query := entityQuery(opts).Start(opts.Cursor).Limit(opts.Limit + 1)
	// The emulator rejects its own cursors for some filtered explicit Key orders.
	// Resume those queries at the exclusive Key boundary instead.
	if opts.AfterKey != nil {
		op := ">"

		if opts.Descending {
			op = "<"
		}

		query = query.FilterField("__key__", op, opts.AfterKey)
	}

	it := c.Run(ctx, query)
	entities := make([]gcdatastore.Entity, 0, opts.Limit)

	for range opts.Limit {
		var properties gcdatastore.PropertyList
		key, err := it.Next(&properties)

		if errors.Is(err, iterator.Done) {
			return entities, nil, nil
		}

		if err != nil {
			return nil, nil, err
		}

		entities = append(entities, gcdatastore.Entity{Key: key, Properties: properties})
	}

	// The following entity determines whether there is another page, but must
	// still be included when that page is fetched.
	cursor, err := it.Cursor()

	if err != nil {
		return nil, nil, err
	}

	if _, err := it.Next(nil); errors.Is(err, iterator.Done) {
		return entities, nil, nil
	} else if err != nil {
		return nil, nil, err
	}

	next := cursor.String()

	if len(opts.Filters) > 0 && opts.Sort == "__key__" {
		next = entities[len(entities)-1].Key.Encode()
	}

	return entities, &next, nil
}
