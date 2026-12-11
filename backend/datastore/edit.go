package datastore

import (
	"context"
	"strings"

	gcdatastore "cloud.google.com/go/datastore"
)

var escapePropertyPath = strings.NewReplacer(`\`, `\\`, "`", "\\`")

func (c *Client) UpdateEntity(ctx context.Context, key *gcdatastore.Key, properties gcdatastore.PropertyList, changedNames []string) error {
	paths := make([]string, 0, len(changedNames))

	for _, name := range changedNames {
		paths = append(paths, "`"+escapePropertyPath.Replace(name)+"`")
	}

	// Include all properties so a legacy server that ignores the mask does not drop unmodified fields.
	// On servers that apply the mask, untouched values keep their original wire representation.
	mutation := gcdatastore.NewUpdate(key, &properties).WithPropertyMask(paths...)
	_, err := c.Mutate(ctx, mutation)

	return err
}
