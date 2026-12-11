package datastore

import (
	"context"
	"errors"

	gcdatastore "cloud.google.com/go/datastore"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Client struct {
	*gcdatastore.Client
}

// NewClient expects the validated emulator address and project ID from config.Load.
func NewClient(ctx context.Context, emulatorHost, projectID string) (*Client, error) {
	client, err := gcdatastore.NewClient(ctx, projectID,
		option.WithEndpoint("passthrough:///"+emulatorHost),
		option.WithoutAuthentication(),
		option.WithGRPCDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
	)

	if err != nil {
		return nil, err
	}

	return &Client{Client: client}, nil
}

func (c *Client) CheckConnection(ctx context.Context) error {
	query := gcdatastore.NewQuery("__kind__").KeysOnly().Limit(1)
	_, err := c.Run(ctx, query).Next(nil)

	if errors.Is(err, iterator.Done) {
		return nil
	}

	return err
}
