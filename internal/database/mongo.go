// Package database provides MongoDB connection and configuration.
package database

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Config holds MongoDB connection settings.
// URI is the connection string (e.g. "mongodb://localhost:27017").
// Database is the name of the database to use.
type Config struct {
	URI      string
	Database string
}

// NewMongoDB creates a MongoDB client, verifies the connection with a ping,
// and returns the database handle and the client.
// The caller should call client.Disconnect(ctx) when shutting down.
// ctx is used for the initial connect and ping; it can be context.Background().
func NewMongoDB(ctx context.Context, cfg Config) (*mongo.Database, *mongo.Client, error) {
	// ApplyURI parses the connection string and sets client options.
	opts := options.Client().ApplyURI(cfg.URI)
	client, err := mongo.Connect(ctx, opts)
	if err != nil {
		return nil, nil, fmt.Errorf("mongo connect: %w", err)
	}

	// Ping with a timeout to ensure the server is reachable.
	// defer cancel() releases the timer when we leave this function.
	ctxPing, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(ctxPing, nil); err != nil {
		_ = client.Disconnect(ctx)
		return nil, nil, fmt.Errorf("mongo ping: %w", err)
	}

	// Database(name) returns a handle to the named database (creates on first use).
	db := client.Database(cfg.Database)
	return db, client, nil
}
