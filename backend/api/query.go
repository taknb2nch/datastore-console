package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	store "datastore-console/backend/datastore"

	"cloud.google.com/go/datastore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const queryTimeout = 10 * time.Second

type queryStore interface {
	CheckConnection(context.Context) error
	ListNamespaces(context.Context) ([]string, error)
	ListKinds(context.Context, string) ([]string, error)
	ListEntities(context.Context, store.ListOptions) ([]datastore.Entity, *string, error)
}

func listNamespaces(client queryStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()

		namespaces, err := client.ListNamespaces(ctx)

		if err != nil {
			writeQueryError(w, err)
			return
		}

		writeJSON(w, http.StatusOK, Namespaces{Namespaces: namespaces})
	}
}

func listKinds(client queryStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		params, err := listParams(r.URL.RawQuery, "namespace")

		if err != nil {
			writeError(w, http.StatusBadRequest, INVALIDARGUMENT, err.Error())
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()

		kinds, err := client.ListKinds(ctx, params.Get("namespace"))

		if err != nil {
			writeQueryError(w, err)
			return
		}

		writeJSON(w, http.StatusOK, Kinds{Kinds: kinds})
	}
}

func listEntities(client queryStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		opts, err := entityListOptions(r.URL.RawQuery)

		if err != nil {
			writeError(w, http.StatusBadRequest, INVALIDARGUMENT, err.Error())
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()

		entities, next, err := client.ListEntities(ctx, opts)

		if err != nil {
			writeQueryError(w, err)
			return
		}

		if next != nil && len(opts.Filters) > 0 {
			token := filterPrefix(opts) + *next
			next = &token
		}

		page := EntityPage{Entities: make([]Entity, 0, len(entities)), NextCursor: next, HasNext: next != nil}

		for _, entity := range entities {
			encoded, err := encodeEntity(entity)

			if err != nil {
				writeError(w, http.StatusInternalServerError, INTERNALERROR, err.Error())
				return
			}

			page.Entities = append(page.Entities, encoded)
		}

		writeJSON(w, http.StatusOK, page)
	}
}

func listParams(raw string, names ...string) (url.Values, error) {
	if len(raw) > 16*1024 {
		return nil, errors.New("Query string is too large.")
	}

	params, err := url.ParseQuery(raw)

	if err != nil {
		return nil, errors.New("Invalid query string.")
	}

	for _, name := range names {
		if len(params[name]) > 1 {
			return nil, fmt.Errorf("Query parameter %q must occur at most once.", name)
		}
	}

	return params, nil
}

func entityListOptions(raw string) (store.ListOptions, error) {
	params, err := listParams(raw, "namespace", "kind", "limit", "cursor", "sort", "direction", "filters")
	var opts store.ListOptions

	if err != nil {
		return opts, err
	}

	opts.Namespace = params.Get("namespace")
	opts.Kind = params.Get("kind")

	if opts.Kind == "" {
		return opts, errors.New("Kind is required.")
	}

	switch params.Get("limit") {
	case "25":
		opts.Limit = 25
	case "50":
		opts.Limit = 50
	case "100":
		opts.Limit = 100
	case "200":
		opts.Limit = 200
	case "":
		if params.Has("limit") {
			return opts, errors.New("Limit must be 25, 50, 100, or 200.")
		}

		opts.Limit = 50
	default:
		return opts, errors.New("Limit must be 25, 50, 100, or 200.")
	}

	opts.Sort = "__key__"

	if params.Has("sort") {
		opts.Sort = params.Get("sort")

		if opts.Sort == "" {
			return opts, errors.New("Sort must be a property name or __key__.")
		}
	}

	switch params.Get("direction") {
	case "desc":
		opts.Descending = true
	case "asc":
	case "":
		if params.Has("direction") {
			return opts, errors.New("Direction must be asc or desc.")
		}
	default:
		return opts, errors.New("Direction must be asc or desc.")
	}

	if params.Has("filters") {
		opts.Filters, err = parseFilters([]byte(params.Get("filters")))

		if err != nil {
			return opts, err
		}
	}

	if params.Has("cursor") {
		rawCursor := params.Get("cursor")
		if len(opts.Filters) > 0 {
			var ok bool
			rawCursor, ok = strings.CutPrefix(rawCursor, filterPrefix(opts))

			if !ok {
				return opts, errors.New("Cursor does not match this query.")
			}
		}

		if len(opts.Filters) > 0 && opts.Sort == "__key__" {
			opts.AfterKey, err = scopedKey(rawCursor, opts.Namespace, opts.Kind)
		} else {
			opts.Cursor, err = datastore.DecodeCursor(rawCursor)
		}

		if rawCursor == "" || err != nil {
			return opts, errors.New("Invalid cursor.")
		}
	}

	return opts, nil
}

func filterPrefix(opts store.ListOptions) string {
	scope, _ := json.Marshal([]any{opts.Namespace, opts.Kind, opts.Sort, opts.Descending, opts.Filters})

	for _, filter := range opts.Filters {
		scope = fmt.Appendf(scope, "%T/", filter.Value)
	}

	return fmt.Sprintf("%x.", sha256.Sum256(scope))
}

func writeQueryError(w http.ResponseWriter, err error) {
	if errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusGatewayTimeout, TIMEOUT, err.Error())
		return
	}

	if errors.Is(err, context.Canceled) {
		writeError(w, http.StatusInternalServerError, INTERNALERROR, "Query canceled.")
		return
	}

	switch status.Code(err) {
	case codes.InvalidArgument, codes.FailedPrecondition:
		writeError(w, http.StatusBadRequest, INVALIDARGUMENT, err.Error())
	case codes.NotFound:
		writeError(w, http.StatusNotFound, NOTFOUND, err.Error())
	case codes.Aborted, codes.AlreadyExists:
		writeError(w, http.StatusConflict, CONFLICT, err.Error())
	case codes.Canceled:
		writeError(w, http.StatusInternalServerError, INTERNALERROR, "Query canceled.")
	case codes.DeadlineExceeded:
		writeError(w, http.StatusGatewayTimeout, TIMEOUT, err.Error())
	default:
		writeError(w, http.StatusServiceUnavailable, EMULATORERROR, err.Error())
	}
}
