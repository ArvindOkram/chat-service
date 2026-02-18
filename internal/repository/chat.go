// Package repository: this file defines ChatRepository (chats and messages). See user.go for UserRepository.
package repository

import (
	"context"

	"chat-service/internal/model"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	chatsCollection    = "chats"
	messagesCollection = "messages"
)

// ChatRepository handles Chat and Message persistence in "chats" and "messages" collections.
type ChatRepository struct {
	chats    *mongo.Collection
	messages *mongo.Collection
}

// NewChatRepository returns a ChatRepository for the given database.
func NewChatRepository(db *mongo.Database) *ChatRepository {
	return &ChatRepository{
		chats:    db.Collection(chatsCollection),
		messages: db.Collection(messagesCollection),
	}
}

// CreateChat inserts a new chat document. Generates an ID if c.ID is empty.
func (r *ChatRepository) CreateChat(ctx context.Context, c *model.Chat) error {
	if c.ID == "" {
		c.ID = primitive.NewObjectID().Hex()
	}
	_, err := r.chats.InsertOne(ctx, c)
	return err
}

// GetChatByID finds one chat by _id. Returns (nil, nil) if not found.
func (r *ChatRepository) GetChatByID(ctx context.Context, id string) (*model.Chat, error) {
	var c model.Chat
	err := r.chats.FindOne(ctx, bson.M{"_id": id}).Decode(&c)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CreateMessage inserts a new message. Used by the WebSocket handler when someone sends a message.
// The message is stored in MongoDB and can be broadcast to other clients by the Hub.
func (r *ChatRepository) CreateMessage(ctx context.Context, m *model.Message) error {
	if m.ID == "" {
		m.ID = primitive.NewObjectID().Hex()
	}
	_, err := r.messages.InsertOne(ctx, m)
	return err
}

// GetMessagesByChatID returns messages for a chat, newest first.
// If limit is 0 or negative, all messages are returned. Use for "load history" or listing messages in a room.
func (r *ChatRepository) GetMessagesByChatID(ctx context.Context, chatID string, limit int64) ([]model.Message, error) {
	// -1 means descending order (newest first).
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	if limit > 0 {
		opts.SetLimit(limit)
	}
	cur, err := r.messages.Find(ctx, bson.M{"chat_id": chatID}, opts)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx) // always close the cursor to release server resources
	var out []model.Message
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}
