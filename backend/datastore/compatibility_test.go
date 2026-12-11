package datastore

import (
	"testing"

	"cloud.google.com/go/datastore"
)

func TestKeyEncodingRoundTrip(t *testing.T) {
	parent := datastore.NameKey("Parent", "ancestor", nil)
	parent.Namespace = "phase-zero"
	key := datastore.IDKey("Child", 9007199254740993, parent)
	key.Namespace = parent.Namespace

	decoded, err := datastore.DecodeKey(key.Encode())

	if err != nil {
		t.Fatal(err)
	}

	if decoded.Namespace != key.Namespace || decoded.Kind != key.Kind || decoded.ID != key.ID ||
		decoded.Parent == nil || decoded.Parent.Kind != parent.Kind ||
		decoded.Parent.Name != parent.Name || decoded.Parent.Namespace != parent.Namespace {
		t.Fatalf("decoded key lost information: %+v (parent %+v)", decoded, decoded.Parent)
	}
}
