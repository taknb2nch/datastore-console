package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"datastore-console/backend/api"
	"datastore-console/backend/config"
	"datastore-console/backend/datastore"
	"datastore-console/backend/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run(ctx context.Context) (err error) {
	cfg, err := config.Load()

	if err != nil {
		return err
	}

	client, err := datastore.NewClient(ctx, cfg.EmulatorHost, cfg.ProjectID)

	if err != nil {
		return fmt.Errorf("create Datastore emulator client: %w", err)
	}

	defer func() {
		err = errors.Join(err, client.Close())
	}()

	listener, err := net.Listen("tcp", cfg.HTTPAddr)

	if err != nil {
		return fmt.Errorf("listen for HTTP requests: %w", err)
	}

	handler := api.NewHandlerWithPorts(cfg.HTTPAddr, cfg.DevHTTPAddr, cfg.ConsolePort, client)
	server := &http.Server{
		Handler:           web.NewHandler(handler),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("Listening on %s", listener.Addr())

	served := make(chan error, 1)

	go func() {
		served <- server.Serve(listener)
	}()

	select {
	case err := <-served:
		return err

	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			return errors.Join(err, server.Close())
		}

		return nil
	}
}
