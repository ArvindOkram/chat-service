// Package model defines the data structures (schemas) used across the app.
// The struct tags tell Go how to encode/decode when using JSON or MongoDB (BSON).
package model

import "time"

// User is stored in the MongoDB "users" collection.
// json:"..." is used when sending HTTP/WebSocket JSON; bson:"..." for MongoDB.
// omitempty means "omit this field if it's the zero value" when encoding.
type User struct {
	ID        string    `json:"id" bson:"_id,omitempty"`
	Username  string    `json:"username" bson:"username"`
	Email     string    `json:"email" bson:"email"`
	CreatedAt time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt time.Time `json:"updated_at" bson:"updated_at"`
}

// Chat represents a conversation/room, stored in the "chats" collection.
// ParticipantIDs holds the user IDs of everyone in the chat.
type Chat struct {
	ID             string   `json:"id" bson:"_id,omitempty"`
	Name           string   `json:"name" bson:"name"`
	ParticipantIDs []string `json:"participant_ids" bson:"participant_ids"`
	CreatedAt      time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt      time.Time `json:"updated_at" bson:"updated_at"`
}

// Message is a single message in a chat, stored in the "messages" collection.
// ChatID and SenderID link the message to a chat and to the user who sent it.
type Message struct {
	ID        string    `json:"id" bson:"_id,omitempty"`
	ChatID    string    `json:"chat_id" bson:"chat_id"`
	SenderID  string    `json:"sender_id" bson:"sender_id"`
	Content   string    `json:"content" bson:"content"`
	CreatedAt time.Time `json:"created_at" bson:"created_at"`
}
