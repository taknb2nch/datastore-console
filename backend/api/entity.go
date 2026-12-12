package api

import (
	"encoding/base64"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"cloud.google.com/go/datastore"
)

type keyValue struct {
	Key       string           `json:"key"`
	KeyPath   []KeyPathElement `json:"keyPath"`
	Namespace string           `json:"namespace"`
}

func encodeKey(key *datastore.Key) (keyValue, error) {
	path := []KeyPathElement{}

	for part := key; part != nil; part = part.Parent {
		var element KeyPathElement
		var err error

		if part.Name != "" {
			err = element.FromKeyPathElement1(KeyPathElement1{Kind: part.Kind, Name: part.Name})
		} else {
			err = element.FromKeyPathElement0(KeyPathElement0{Kind: part.Kind, Id: strconv.FormatInt(part.ID, 10)})
		}

		if err != nil {
			return keyValue{}, err
		}

		path = append(path, element)
	}

	slices.Reverse(path)

	return keyValue{Key: key.Encode(), KeyPath: path, Namespace: key.Namespace}, nil
}

func encodeEntity(entity datastore.Entity) (Entity, error) {
	key, err := encodeKey(entity.Key)

	if err != nil {
		return Entity{}, err
	}

	properties, err := encodeProperties(entity.Properties)

	if err != nil {
		return Entity{}, err
	}

	return Entity{Key: key.Key, KeyPath: key.KeyPath, Properties: properties}, nil
}

func encodeProperties(properties []datastore.Property) ([]Property, error) {
	result := make([]Property, 0, len(properties))

	for _, property := range properties {
		kind, value, editable, err := encodeValue(property.Value)

		if err != nil {
			return nil, fmt.Errorf("property %q: %w", property.Name, err)
		}

		result = append(result, Property{
			Name: property.Name, Type: kind, Value: value,
			Indexed: !property.NoIndex, Editable: editable,
		})
	}

	return result, nil
}

type typedValue struct {
	Type  PropertyType `json:"type"`
	Value any          `json:"value"`
}

type embeddedValue struct {
	Key        *keyValue  `json:"key,omitempty"`
	Properties []Property `json:"properties"`
}

func encodeValue(value any) (PropertyType, any, bool, error) {
	switch value := value.(type) {
	case nil:
		return PropertyTypeNull, nil, false, nil
	case string:
		return PropertyTypeString, value, true, nil
	case int64:
		return PropertyTypeInteger, strconv.FormatInt(value, 10), true, nil
	case float64:
		return PropertyTypeDouble, strconv.FormatFloat(value, 'g', -1, 64), !math.IsNaN(value) && !math.IsInf(value, 0), nil
	case bool:
		return PropertyTypeBoolean, value, true, nil
	case time.Time:
		return PropertyTypeTimestamp, value.UTC().Format(time.RFC3339Nano), true, nil
	case []byte:
		return PropertyTypeBlob, base64.StdEncoding.EncodeToString(value), false, nil
	case datastore.GeoPoint:
		point := struct {
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		}{Latitude: value.Lat, Longitude: value.Lng}

		return PropertyTypeGeoPoint, point, false, nil
	case *datastore.Key:
		key, err := encodeKey(value)

		return PropertyTypeKey, key, false, err
	case []any:
		editable := false
		items := make([]typedValue, 0, len(value))

		for _, item := range value {
			kind, encoded, canEdit, err := encodeValue(item)

			if err != nil {
				return PropertyTypeArray, nil, false, err
			}

			editable = editable || canEdit
			items = append(items, typedValue{Type: kind, Value: encoded})
		}

		return PropertyTypeArray, items, editable, nil
	case *datastore.Entity:
		properties, err := encodeProperties(value.Properties)

		if err != nil {
			return PropertyTypeEmbeddedEntity, nil, false, err
		}

		embedded := embeddedValue{Properties: properties}

		if value.Key != nil {
			key, err := encodeKey(value.Key)

			if err != nil {
				return PropertyTypeEmbeddedEntity, nil, false, err
			}

			embedded.Key = &key
		}

		editable := slices.ContainsFunc(properties, func(p Property) bool { return p.Editable })

		return PropertyTypeEmbeddedEntity, embedded, editable, nil
	default:
		return "", nil, false, fmt.Errorf("unsupported Datastore value %T", value)
	}
}
