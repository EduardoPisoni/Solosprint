// Package mongodb owns the MongoDB client: connecting, health checks and
// shutdown. Repositories get their collections from Store.Database.
package mongodb

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// serverSelectionTimeout bounds how long an operation waits for a usable
// server, so a missing database fails fast instead of hanging for 30s.
const serverSelectionTimeout = 5 * time.Second

// Store wraps a connected MongoDB client and the application database.
type Store struct {
	client *mongo.Client
	db     *mongo.Database
}

// Connect opens a client for uri and pings the primary, so a bad URI or an
// unreachable server is reported at startup rather than on the first request.
func Connect(ctx context.Context, uri, dbName string) (*Store, error) {
	opts := options.Client().
		ApplyURI(uri).
		SetServerSelectionTimeout(serverSelectionTimeout)

	client, err := mongo.Connect(opts)
	if err != nil {
		return nil, fmt.Errorf("mongodb connect: %w", err)
	}

	if err := client.Ping(ctx, readpref.Primary()); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("mongodb ping: %w", err)
	}

	return &Store{client: client, db: client.Database(dbName)}, nil
}

// Ping checks that the primary is reachable.
func (s *Store) Ping(ctx context.Context) error {
	return s.client.Ping(ctx, readpref.Primary())
}

// Database returns the application database.
func (s *Store) Database() *mongo.Database {
	return s.db
}

// Close disconnects the client, waiting for in-flight operations until ctx
// is done.
func (s *Store) Close(ctx context.Context) error {
	return s.client.Disconnect(ctx)
}
