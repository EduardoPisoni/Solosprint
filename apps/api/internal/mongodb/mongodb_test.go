package mongodb

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestConnect runs against a real server. Set MONGO_TEST_URI to enable it,
// e.g. mongodb://localhost:27017/?directConnection=true
func TestConnect(t *testing.T) {
	uri := os.Getenv("MONGO_TEST_URI")
	if uri == "" {
		t.Skip("MONGO_TEST_URI not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	store, err := Connect(ctx, uri, "solosprint_test")
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer func() { _ = store.Close(context.Background()) }()

	if err := store.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if got := store.Database().Name(); got != "solosprint_test" {
		t.Fatalf("database = %q, want solosprint_test", got)
	}
}

func TestConnectUnreachable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Port 1 on localhost refuses connections, so the ping must fail.
	_, err := Connect(ctx, "mongodb://127.0.0.1:1/?directConnection=true", "x")
	if err == nil {
		t.Fatal("Connect succeeded, want error")
	}
}

func TestConnectInvalidURI(t *testing.T) {
	_, err := Connect(context.Background(), "not-a-uri", "x")
	if err == nil {
		t.Fatal("Connect succeeded, want error")
	}
}
