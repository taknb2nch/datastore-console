package datastore

import (
	"context"
	"os"
	"testing"
	"time"
)

// Run against a dedicated Firestore emulator in Datastore mode.
func TestEmulatorConnection(t *testing.T) {
	host := os.Getenv("TEST_DATASTORE_EMULATOR_HOST")

	if host == "" {
		t.Skip("set TEST_DATASTORE_EMULATOR_HOST to run the emulator integration test")
	}

	// Verify that the explicit emulator connection also works with no SDK
	// emulator setting or application-default credentials.
	t.Setenv("DATASTORE_EMULATOR_HOST", "")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "/nonexistent/datastore-console-test-credentials.json")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	client, err := NewClient(ctx, host, "datastore-console-test")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})

	if err := client.CheckConnection(ctx); err != nil {
		t.Fatal(err)
	}
}
