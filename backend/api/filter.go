package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"cloud.google.com/go/datastore"
	store "datastore-console/backend/datastore"
)

func parseFilters(raw json.RawMessage) ([]datastore.PropertyFilter, error) {
	// A missing or null value must never become an empty string comparison.
	var inputs []struct {
		Name     string
		Operator FilterOperator
		Type     FilterType
		Value    *string
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	if !utf8.Valid(raw) || !json.Valid(raw) || decoder.Decode(&inputs) != nil || len(inputs) == 0 {
		return nil, errors.New("Expected a non-empty array of filters.")
	}

	types := map[FilterType]any{FilterTypeBoolean: false, FilterTypeString: "", FilterTypeDouble: float64(0), FilterTypeInteger: int64(0), FilterTypeTimestamp: time.Time{}}
	filters := make([]datastore.PropertyFilter, 0, len(inputs))

	for _, in := range inputs {
		if in.Name == "" || strings.Contains(in.Name, ".") || metadataKind(in.Name) || !in.Operator.Valid() || !in.Type.Valid() || in.Value == nil {
			return nil, errors.New("Invalid property, operator, type or value.")
		}

		var input any = *in.Value

		if in.Type == FilterTypeBoolean {
			if input != "true" && input != "false" {
				return nil, errors.New("Expected true or false.")
			}

			input = input == "true"
		}

		value, err := editScalar(datastore.Property{Value: types[in.Type]}, input)

		if err != nil {
			return nil, err
		}

		filters = append(filters, datastore.PropertyFilter{FieldName: in.Name, Operator: string(in.Operator), Value: value})
	}

	return filters, nil
}

func deleteMatchingEntities(client deleteStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Namespace *string
			Kind      string
			Filters   json.RawMessage
			Sort      string
			Direction DeleteMatchingRequestDirection
		}

		if err := decodeJSON(w, r, &body); err != nil {
			writeError(w, 400, INVALIDARGUMENT, err.Error())
			return
		}

		if body.Namespace == nil || validateDeleteKind(body.Kind) != nil || body.Sort == "" || !body.Direction.Valid() {
			writeError(w, 400, INVALIDARGUMENT, "Invalid namespace, kind or sort.")
			return
		}

		filters, err := parseFilters(body.Filters)

		if err != nil {
			writeError(w, 400, INVALIDARGUMENT, err.Error())
			return
		}

		opts := store.ListOptions{
			Namespace: *body.Namespace, Kind: body.Kind, Filters: filters,
			Sort: body.Sort, Descending: body.Direction == "desc",
		}

		ctx, cancel := context.WithTimeout(r.Context(), deleteTimeout)
		defer cancel()
		writeDeleteResult(w, client.DeleteMatchingEntities(ctx, opts))
	}
}
