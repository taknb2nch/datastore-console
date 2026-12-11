package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"
)

const statusTimeout = 3 * time.Second

func NewHandler(httpAddr string, checkConnection func(context.Context) error) http.Handler {
	bindHost, bindPort, err := net.SplitHostPort(httpAddr)
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), statusTimeout)
		defer cancel()

		result := Status{Connected: true}
		if err := checkConnection(ctx); err != nil {
			message := "Could not connect to the Datastore emulator: " + err.Error()
			result = Status{Connected: false, Message: &message}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, defaultPort := "http", "80"
		if r.TLS != nil {
			scheme, defaultPort = "https", "443"
		}
		host, port, ok := splitAuthority(r.Host, defaultPort)
		if !ok || port != bindPort || !allowedHost(host, bindHost) {
			writeInvalidArgument(w, "Invalid Host.")
			return
		}

		if origins := r.Header.Values("Origin"); len(origins) > 0 {
			authority, sameScheme := strings.CutPrefix(origins[0], scheme+"://")
			originHost, originPort, valid := splitAuthority(authority, defaultPort)
			if len(origins) != 1 || !sameScheme || !valid || originPort != port || !strings.EqualFold(originHost, host) {
				writeInvalidArgument(w, "Invalid Origin.")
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
	if bindHost != "" && !bindIP.IsUnspecified() {
		return strings.EqualFold(host, bindHost)
	}
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

func writeInvalidArgument(w http.ResponseWriter, message string) {
	var body Error
	body.Error.Code = INVALIDARGUMENT
	body.Error.Message = message
	writeJSON(w, http.StatusBadRequest, body)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
