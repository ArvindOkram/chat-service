# chat-service

A Go chat service with MongoDB and WebSocket support.

## Prerequisites

- [Go 1.23+](https://go.dev/dl/)
- [MongoDB](https://www.mongodb.com/try/download/community) (local or remote)

## Configuration

| Env | Default | Description |
|-----|---------|-------------|
| `MONGODB_URI` | `mongodb://localhost:27017` | MongoDB connection URI |
| `MONGODB_DATABASE` | `chat` | Database name |

## Run

```bash
# Start MongoDB (e.g. Docker: docker run -d -p 27017:27017 mongo:latest)
go run ./cmd/chat-service
```

Server listens on **:8080**.

## Endpoints

- **GET /health** – Health check (returns `{"status":"ok"}`).
- **GET /ws?chat_id=&user_id=** – WebSocket upgrade. Query params:
  - `chat_id` – Chat/room ID (create a chat and use its ID, or use any string for the same room).
  - `user_id` – Sender ID (e.g. user’s MongoDB `_id` or username).

### WebSocket message format

**Send (client → server):** JSON with a `content` field:

```json
{"content": "Hello everyone"}
```

**Receive (server → client):** Full message object broadcast to the room:

```json
{"id":"...","chat_id":"...","sender_id":"...","content":"Hello everyone","created_at":"..."}
```

Messages are persisted in MongoDB in the `messages` collection and broadcast to all clients in the same `chat_id`.

## Build

```bash
go build -o chat-service ./cmd/chat-service
```

## Test

```bash
go test ./...
```

## MongoDB collections (schemas)

- **users** – `_id`, `username`, `email`, `created_at`, `updated_at`
- **chats** – `_id`, `name`, `participant_ids`, `created_at`, `updated_at`
- **messages** – `_id`, `chat_id`, `sender_id`, `content`, `created_at`

Use the repository APIs to create users and chats; the WebSocket handler creates messages when clients send `content`.
