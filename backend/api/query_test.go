package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	store "datastore-console/backend/datastore"

	"cloud.google.com/go/datastore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type entityLister struct {
	consoleStore
	list func(context.Context, store.ListOptions) ([]datastore.Entity, *string, error)
}

func (l entityLister) ListEntities(ctx context.Context, opts store.ListOptions) ([]datastore.Entity, *string, error) {
	return l.list(ctx, opts)
}

func TestListEntitiesValidation(t *testing.T) {
	handler := NewHandler("127.0.0.1:8080", entityLister{list: func(context.Context, store.ListOptions) ([]datastore.Entity, *string, error) {
		t.Fatal("invalid request reached the emulator")
		return nil, nil, nil
	}})

	for _, query := range []string{
		"", "kind=", "kind=A&kind=B", "kind=A&limit=10", "kind=A&limit=201", "kind=A&limit=500", "kind=A&limit=",
		"kind=A&direction=DESC", "kind=A&direction=", "kind=A&sort=",
		"kind=A&cursor=", "kind=A&cursor=%21", "kind=%zz", "kind=" + strings.Repeat("a", 16*1024),
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "http://127.0.0.1:8080/api/entities?"+query, nil))

		var body Error

		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil ||
			response.Code != 400 || body.Error.Code != INVALIDARGUMENT || body.Error.Message == "" {
			t.Fatalf("query %.50q: status %d, body %s", query, response.Code, response.Body)
		}
	}
}

func TestListEntitiesError(t *testing.T) {
	for _, tt := range []struct {
		err  error
		http int
		code ErrorErrorCode
	}{
		{status.Error(codes.InvalidArgument, "invalid cursor contents"), 400, INVALIDARGUMENT},
		{status.Error(codes.FailedPrecondition, "index is unavailable"), 400, INVALIDARGUMENT},
		{context.DeadlineExceeded, 504, TIMEOUT},
		{context.Canceled, 500, INTERNALERROR},
		{status.Error(codes.Canceled, "canceled"), 500, INTERNALERROR},
		{status.Error(codes.DeadlineExceeded, "deadline"), 504, TIMEOUT},
		{errors.New("emulator unavailable"), 503, EMULATORERROR},
	} {
		handler := NewHandler("127.0.0.1:8080", entityLister{list: func(ctx context.Context, opts store.ListOptions) ([]datastore.Entity, *string, error) {
			if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > queryTimeout {
				t.Error("expected bounded query")
			}

			if opts.Kind != "Item" || opts.Namespace != "" || opts.Limit != 50 || opts.Sort != "__key__" || opts.Descending {
				t.Errorf("unexpected query defaults: %+v", opts)
			}

			return nil, nil, tt.err
		}})

		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "http://127.0.0.1:8080/api/entities?kind=Item", nil))

		var body Error

		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil ||
			response.Code != tt.http || body.Error.Code != tt.code || body.Error.Message == "" {
			t.Errorf("error %v: status %d, body %s", tt.err, response.Code, response.Body)
		}
	}
}

type metadataErrorStore struct {
	consoleStore
}

func (metadataErrorStore) ListNamespaces(context.Context) ([]string, error) {
	return nil, status.Error(codes.Unavailable, "metadata unavailable")
}

func (metadataErrorStore) ListKinds(_ context.Context, namespace string) ([]string, error) {
	if namespace != "test" {
		return nil, status.Error(codes.Internal, "wrong namespace")
	}

	return nil, status.Error(codes.DeadlineExceeded, "metadata query timed out")
}

func TestListMetadataError(t *testing.T) {
	handler := NewHandler("127.0.0.1:8080", metadataErrorStore{})

	for _, tt := range []struct {
		path string
		http int
		code ErrorErrorCode
	}{
		{"/api/namespaces", 503, EMULATORERROR},
		{"/api/kinds?namespace=test", 504, TIMEOUT},
		{"/api/kinds?namespace=test&namespace=other", 400, INVALIDARGUMENT},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "http://127.0.0.1:8080"+tt.path, nil))

		var body Error

		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil ||
			response.Code != tt.http || body.Error.Code != tt.code || body.Error.Message == "" {
			t.Errorf("%s: status %d, body %s", tt.path, response.Code, response.Body)
		}
	}
}
