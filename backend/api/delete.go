package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	store "datastore-console/backend/datastore"

	"cloud.google.com/go/datastore"
)

const deleteTimeout = 60 * time.Second

type deleteStore interface {
	DeleteMatchingEntities(context.Context, store.ListOptions) error
	DeleteEntities(context.Context, []*datastore.Key) error
	DeleteAllEntities(context.Context, string, string) error
}

func metadataKind(kind string) bool {
	return strings.HasPrefix(kind, "__") && strings.HasSuffix(kind, "__")
}

func validateDeleteKind(kind string) error {
	if kind == "" {
		return errors.New("Kind is required.")
	}

	if metadataKind(kind) {
		return errors.New("Metadata kinds are read-only.")
	}

	return nil
}

func deleteEntity(client deleteStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key, err := entityKey(r.URL.RawQuery)

		if err == nil {
			err = validateDeleteKind(key.Kind)
		}

		if err != nil {
			writeError(w, http.StatusBadRequest, INVALIDARGUMENT, err.Error())
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), deleteTimeout)
		defer cancel()
		writeDeleteResult(w, client.DeleteEntities(ctx, []*datastore.Key{key}))
	}
}

func deleteSelectedEntities(client deleteStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		keys, err := selectedKeys(w, r)

		if err != nil {
			writeError(w, http.StatusBadRequest, INVALIDARGUMENT, err.Error())
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), deleteTimeout)
		defer cancel()
		writeDeleteResult(w, client.DeleteEntities(ctx, keys))
	}
}

func selectedKeys(w http.ResponseWriter, r *http.Request) ([]*datastore.Key, error) {
	params, err := listParams(r.URL.RawQuery, "namespace", "kind")

	if err != nil {
		return nil, err
	}

	namespace, kind := params.Get("namespace"), params.Get("kind")

	if err := validateDeleteKind(kind); err != nil {
		return nil, err
	}

	var body DeleteRequest

	if err := decodeJSON(w, r, &body); err != nil {
		return nil, err
	}

	if len(body.Keys) == 0 {
		return nil, errors.New("At least one key is required.")
	}

	keys := make([]*datastore.Key, 0, len(body.Keys))
	seen := make(map[string]bool, len(body.Keys))

	for _, encoded := range body.Keys {
		key, err := scopedKey(encoded, namespace, kind)

		if err != nil {
			return nil, err
		}

		canonical := key.Encode()

		if !seen[canonical] {
			seen[canonical] = true
			keys = append(keys, key)
		}
	}

	return keys, nil
}

func deleteAllEntities(client deleteStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Namespace *string `json:"namespace"`
			Kind      string  `json:"kind"`
		}

		if err := decodeJSON(w, r, &body); err != nil {
			writeError(w, http.StatusBadRequest, INVALIDARGUMENT, err.Error())
			return
		}

		if body.Namespace == nil {
			writeError(w, http.StatusBadRequest, INVALIDARGUMENT, "Namespace is required. Use an empty string for the default Namespace.")
			return
		}

		if err := validateDeleteKind(body.Kind); err != nil {
			writeError(w, http.StatusBadRequest, INVALIDARGUMENT, err.Error())
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), deleteTimeout)
		defer cancel()
		writeDeleteResult(w, client.DeleteAllEntities(ctx, *body.Namespace, body.Kind))
	}
}

func writeDeleteResult(w http.ResponseWriter, err error) {
	if err != nil {
		writeQueryError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
