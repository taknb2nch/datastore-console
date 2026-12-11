package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/datastore"
)

const maxPatchBytes = 8 << 20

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

	key, err := datastore.DecodeKey(params.Get("key"))

	if err != nil || key == nil || key.Kind != params.Get("kind") || key.Namespace != params.Get("namespace") {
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
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))

	if len(r.Header.Values("Content-Type")) != 1 || err != nil || mediaType != "application/json" {
		return nil, errors.New("Content-Type must be application/json.")
	}

	var body struct {
		Changes []propertyChange `json:"changes"`
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPatchBytes))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&body); err != nil {
		return nil, fmt.Errorf("Invalid changes: %w", err)
	}

	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF || len(body.Changes) == 0 {
		return nil, errors.New("Expected one JSON object with at least one change.")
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
			if strings.HasPrefix(key.Kind, "__") && strings.HasSuffix(key.Kind, "__") {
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
