package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"time"

	"cloud.google.com/go/datastore"
)

type entityStore interface {
	Get(context.Context, *datastore.Key, interface{}) error
	UpdateEntity(context.Context, *datastore.Key, datastore.PropertyList, []string) error
}

type propertyChange struct {
	Name  *string         `json:"name"`
	Value json.RawMessage `json:"value"`
}

func entityKey(raw string) (*datastore.Key, error) {
	params, err := listParams(raw, "namespace", "kind", "key")

	if err != nil {
		return nil, err
	}

	return scopedKey(params.Get("key"), params.Get("namespace"), params.Get("kind"))
}

func scopedKey(encoded, namespace, kind string) (*datastore.Key, error) {
	key, err := datastore.DecodeKey(encoded)

	if err != nil || key == nil || key.Kind != kind || key.Namespace != namespace {
		return nil, errors.New("Key must match the requested Namespace and Kind.")
	}

	for part := key; part != nil; part = part.Parent {
		if part.Incomplete() || part.Namespace != key.Namespace || part.Kind == "" ||
			(part.Name != "" && part.ID != 0) {
			return nil, errors.New("Invalid entity key path.")
		}
	}

	return key, nil
}

func decodeChanges(w http.ResponseWriter, r *http.Request) ([]propertyChange, error) {
	var body struct {
		Changes []propertyChange `json:"changes"`
	}

	if err := decodeJSON(w, r, &body); err != nil {
		return nil, err
	}

	if len(body.Changes) == 0 {
		return nil, errors.New("Expected at least one change.")
	}

	for _, change := range body.Changes {
		if change.Name == nil || len(change.Value) == 0 {
			return nil, errors.New("Each change requires a property name and value.")
		}
	}

	return body.Changes, nil
}

func entityDetails(client entityStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key, err := entityKey(r.URL.RawQuery)

		if err != nil {
			writeError(w, http.StatusBadRequest, INVALIDARGUMENT, err.Error())
			return
		}

		var changes []propertyChange

		if r.Method == http.MethodPatch {
			if metadataKind(key.Kind) {
				writeError(w, http.StatusBadRequest, INVALIDARGUMENT, "Metadata kinds are read-only.")
				return
			}

			changes, err = decodeChanges(w, r)

			if err != nil {
				writeError(w, http.StatusBadRequest, INVALIDARGUMENT, err.Error())
				return
			}
		}

		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()

		var properties datastore.PropertyList

		if err := client.Get(ctx, key, &properties); err != nil {
			if errors.Is(err, datastore.ErrNoSuchEntity) {
				writeError(w, http.StatusNotFound, NOTFOUND, "Entity not found.")
				return
			}

			writeQueryError(w, err)
			return
		}

		var changedNames []string

		if len(changes) != 0 {
			changedNames, err = applyChanges(properties, changes)

			if err != nil {
				writeError(w, http.StatusBadRequest, INVALIDARGUMENT, err.Error())
				return
			}
		}

		result, err := encodeEntity(datastore.Entity{Key: key, Properties: properties})

		if err != nil {
			writeError(w, http.StatusInternalServerError, INTERNALERROR, err.Error())
			return
		}

		if len(changedNames) != 0 {
			if err := client.UpdateEntity(ctx, key, properties, changedNames); err != nil {
				writeQueryError(w, err)
				return
			}
		}

		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
	}
}

func applyChanges(properties datastore.PropertyList, changes []propertyChange) ([]string, error) {
	byName := make(map[string]int, len(properties))

	for index, property := range properties {
		byName[property.Name] = index
	}

	changedNames := make([]string, 0, len(changes))

	for _, change := range changes {
		name := *change.Name
		index, ok := byName[name]

		if !ok {
			return nil, fmt.Errorf("Unknown or repeated property %q.", name)
		}

		value, err := editedValue(properties[index], change.Value)

		if err != nil {
			return nil, fmt.Errorf("Property %q: %w", name, err)
		}

		delete(byName, name)
		properties[index].Value = value
		changedNames = append(changedNames, name)
	}

	return changedNames, nil
}

var (
	decimalPattern   = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)
	timestampPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?(?:Z|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])$`)
)

func editedValue(property datastore.Property, raw json.RawMessage) (any, error) {
	var value any

	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, errors.New("Invalid value.")
	}

	switch property.Value.(type) {
	case []any, *datastore.Entity:
		input, ok := value.(string)

		if !ok || json.Unmarshal([]byte(input), &value) != nil {
			return nil, errors.New("Expected a JSON array of typed values.")
		}

		return editContainer(property, value)
	}

	return editScalar(property, value)
}

func editScalar(property datastore.Property, value any) (any, error) {
	if _, ok := property.Value.(bool); ok {
		if value, ok := value.(bool); ok {
			return value, nil
		}

		return nil, errors.New("Expected a Boolean.")
	}

	input, isString := value.(string)

	switch current := property.Value.(type) {
	case string:
		if !isString {
			return nil, errors.New("Expected a String.")
		}

		if !property.NoIndex && len(input) > 1500 {
			return nil, errors.New("An indexed String must be at most 1500 bytes.")
		}

		if len(input) > 1_000_000 {
			return nil, errors.New("A String must be at most 1000000 bytes.")
		}

		return input, nil
	case int64:
		parsed, err := strconv.ParseInt(input, 10, 64)

		if err == nil {
			return parsed, nil
		}

		return nil, errors.New("Expected a decimal Integer string in the int64 range.")
	case float64:
		if math.IsNaN(current) || math.IsInf(current, 0) {
			return nil, errors.New("This property is read-only.")
		}

		parsed, err := strconv.ParseFloat(input, 64)

		if err == nil && !math.IsInf(parsed, 0) && decimalPattern.MatchString(input) {
			return parsed, nil
		}

		return nil, errors.New("Expected a finite decimal Double string.")
	case time.Time:
		parsed, err := time.Parse(time.RFC3339Nano, input)

		if err == nil && timestampPattern.MatchString(input) && parsed.UTC().Year() >= 1 && parsed.UTC().Year() <= 9999 {
			if parsed.Nanosecond()%1000 != 0 {
				return nil, errors.New("Timestamp precision must be representable in whole microseconds.")
			}

			return parsed.UTC(), nil
		}

		return nil, errors.New("Expected an RFC3339 Timestamp with up to nine fractional digits.")
	default:
		return nil, errors.New("This property is read-only.")
	}
}

func editContainer(property datastore.Property, input any) (any, error) {
	rows, ok := input.([]any)
	invalid := errors.New("Keep the original names, types and element count.")

	if !ok {
		return nil, invalid
	}

	switch current := property.Value.(type) {
	case []any:
		if len(rows) != len(current) {
			return nil, invalid
		}

		items := make([]any, len(current))

		for i, item := range current {
			row, ok := rows[i].([]any)

			if !ok || len(row) != 2 {
				return nil, invalid
			}

			value, err := editNested(datastore.Property{Value: item, NoIndex: property.NoIndex}, row)

			if err != nil {
				return nil, fmt.Errorf("[%d]: %w", i, err)
			}

			items[i] = value
		}

		return items, nil
	case *datastore.Entity:
		if len(rows) != len(current.Properties) {
			return nil, invalid
		}

		entity := *current
		entity.Properties = append([]datastore.Property(nil), current.Properties...)
		indices := make(map[string]int, len(rows))

		for i, p := range entity.Properties {
			indices[p.Name] = i
		}

		for _, item := range rows {
			row, ok := item.([]any)

			if !ok || len(row) != 3 {
				return nil, invalid
			}

			name, isName := row[0].(string)
			i, found := indices[name]

			if !isName || !found {
				return nil, invalid
			}

			delete(indices, name)
			value, err := editNested(entity.Properties[i], row[1:])

			if err != nil {
				return nil, fmt.Errorf("%q: %w", name, err)
			}

			entity.Properties[i].Value = value
		}

		return &entity, nil
	}

	return nil, invalid
}

func editNested(p datastore.Property, row []any) (any, error) {
	kind, encoded, editable, err := encodeValue(p.Value)

	if err != nil || row[0] != string(kind) {
		return nil, errors.New("Keep the original type.")
	}

	if kind == PropertyTypeArray || kind == PropertyTypeEmbeddedEntity {
		return editContainer(p, row[1])
	}

	// Compare the JSON representation, retaining the original native value on equality.
	raw, err := json.Marshal(encoded)
	var original any

	if err != nil || json.Unmarshal(raw, &original) != nil {
		return nil, errors.New("Invalid stored value.")
	}

	if reflect.DeepEqual(original, row[1]) {
		return p.Value, nil
	}

	if !editable {
		return nil, errors.New("This value is read-only.")
	}

	return editScalar(p, row[1])
}
