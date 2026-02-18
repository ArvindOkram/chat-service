// Package repository handles reading and writing to MongoDB (users, chats, messages).
package repository

import (
	"context"

	"chat-service/internal/model"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

const usersCollection = "users"

// UserRepository handles User persistence in the "users" collection.
// It holds a reference to the MongoDB collection (coll).
type UserRepository struct {
	coll *mongo.Collection
}

// NewUserRepository returns a UserRepository that uses the given database.
// In Go, constructors are often named NewXxx when they create a struct.
func NewUserRepository(db *mongo.Database) *UserRepository {
	return &UserRepository{coll: db.Collection(usersCollection)}
}

// Create inserts a new user into MongoDB.
// If u.ID is empty, we generate a new ID using MongoDB's ObjectID (as a hex string).
// ctx is used for cancellation and timeouts; pass it through from HTTP handlers.
func (r *UserRepository) Create(ctx context.Context, u *model.User) error {
	if u.ID == "" {
		u.ID = primitive.NewObjectID().Hex()
	}
	_, err := r.coll.InsertOne(ctx, u)
	return err
}

// GetByID finds one user by their _id.
// Returns (nil, nil) if no document is found (mongo.ErrNoDocuments).
// Returns (nil, err) if a real error occurred (e.g. connection issue).
func (r *UserRepository) GetByID(ctx context.Context, id string) (*model.User, error) {
	var u model.User
	err := r.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&u)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// GetByUsername finds one user by their username field.
// Same return semantics as GetByID: (nil, nil) when not found.
func (r *UserRepository) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	var u model.User
	err := r.coll.FindOne(ctx, bson.M{"username": username}).Decode(&u)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}
