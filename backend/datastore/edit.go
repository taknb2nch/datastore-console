package datastore

import (
	"context"
	"strings"

	gcdatastore "cloud.google.com/go/datastore"
)

var escapePropertyPath = strings.NewReplacer(`\`, `\\`, "`", "\\`")

func (c *Client) UpdateEntity(ctx context.Context, key *gcdatastore.Key, changes gcdatastore.PropertyList) error {
	paths := make([]string, 0, len(changes))

	for _, property := range changes {
		paths = append(paths, "`"+escapePropertyPath.Replace(property.Name)+"`")
	}

	// The mask preserves stored values and per-element index flags that PropertyList cannot round-trip.
	mutation := gcdatastore.NewUpdate(key, &changes).WithPropertyMask(paths...)
	_, err := c.Mutate(ctx, mutation)

	return err
}
