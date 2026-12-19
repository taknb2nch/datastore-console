package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"
)

const statusTimeout = 3 * time.Second
const maxJSONBytes = 8 << 20

var version = "dev"

type consoleStore interface {
	queryStore
	entityStore
	deleteStore
}

func NewHandler(httpAddr string, store consoleStore) http.Handler {
	return NewHandlerWithPorts(httpAddr, "", "", store)
}

func NewHandlerWithPorts(httpAddr, devHTTPAddr, consolePort string, store consoleStore) http.Handler {
	bindHost, bindPort, err := net.SplitHostPort(httpAddr)
	devHost, devPort, _ := net.SplitHostPort(devHTTPAddr)

	if err != nil {
		panic(err)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), statusTimeout)
		defer cancel()

		result := Status{Connected: true, Version: version}

		if err := store.CheckConnection(ctx); err != nil {
			message := "Could not connect to the Datastore emulator: " + err.Error()
			result.Connected = false
			result.Message = &message
		}

		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
	})

	for path, read := range map[string]http.HandlerFunc{
		"/api/namespaces": listNamespaces(store),
		"/api/kinds":      listKinds(store),
		"/api/entities":   listEntities(store),
	} {
		mux.HandleFunc("GET "+path, read)
	}

	for _, path := range []string{"/api/status", "/api/namespaces", "/api/kinds", "/api/entities"} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, INVALIDARGUMENT, "Method not allowed.")
		})
	}

	details := entityDetails(store)
	mux.HandleFunc("GET /api/entity", details)
	mux.HandleFunc("PATCH /api/entity", details)
	mux.HandleFunc("DELETE /api/entity", deleteEntity(store))
	mux.HandleFunc("/api/entity", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", "GET, HEAD, PATCH, DELETE")
		writeError(w, http.StatusMethodNotAllowed, INVALIDARGUMENT, "Method not allowed.")
	})

	for path, remove := range map[string]http.HandlerFunc{
		"/api/entities/delete":          deleteSelectedEntities(store),
		"/api/entities/delete-matching": deleteMatchingEntities(store),
		"/api/entities/delete-all":      deleteAllEntities(store),
	} {
		mux.HandleFunc("POST "+path, remove)
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Allow", "POST")
			writeError(w, http.StatusMethodNotAllowed, INVALIDARGUMENT, "Method not allowed.")
		})
	}

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, NOTFOUND, "API endpoint not found.")
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, defaultPort := "http", "80"

		if r.TLS != nil {
			scheme, defaultPort = "https", "443"
		}

		host, port, ok := splitAuthority(r.Host, defaultPort)

		direct := port == bindPort && allowedHost(host, bindHost)
		development := net.ParseIP(devHost).IsLoopback() && host == devHost && port == devPort

		published := consolePort != "" && port == consolePort &&
			(host == "127.0.0.1" || strings.EqualFold(host, "localhost"))

		if !ok || (!direct && !development && !published) {
			writeError(w, http.StatusBadRequest, INVALIDARGUMENT, "Invalid Host.")
			return
		}

		if origins := r.Header.Values("Origin"); len(origins) > 0 {
			authority, sameScheme := strings.CutPrefix(origins[0], scheme+"://")
			originHost, originPort, valid := splitAuthority(authority, defaultPort)

			if len(origins) != 1 || !sameScheme || !valid || originPort != port || !strings.EqualFold(originHost, host) {
				writeError(w, http.StatusBadRequest, INVALIDARGUMENT, "Invalid Origin.")
				return
			}
		}

		mux.ServeHTTP(w, r)
	})
}

func splitAuthority(authority, defaultPort string) (host, port string, ok bool) {
	host, port, err := net.SplitHostPort(authority)

	if err != nil {
		host, port = authority, defaultPort

		if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
			host = host[1 : len(host)-1]
			return host, port, net.ParseIP(host) != nil
		}

		return host, port, host != "" && !strings.ContainsAny(host, ":[]")
	}

	return host, port, host != ""
}

func allowedHost(host, bindHost string) bool {
	bindIP := net.ParseIP(bindHost)

	if bindHost != "" && !strings.EqualFold(bindHost, "localhost") && !bindIP.IsLoopback() && !bindIP.IsUnspecified() {
		return strings.EqualFold(host, bindHost)
	}

	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

func decodeJSON(w http.ResponseWriter, r *http.Request, body any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))

	if len(r.Header.Values("Content-Type")) != 1 || err != nil || mediaType != "application/json" {
		return errors.New("Content-Type must be application/json.")
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBytes))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(body); err != nil {
		return fmt.Errorf("Invalid JSON body: %w", err)
	}

	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return errors.New("Expected one JSON object.")
	}

	return nil
}

func writeError(w http.ResponseWriter, status int, code ErrorErrorCode, message string) {
	var body Error
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
