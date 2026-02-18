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

---

## Project structure (code overview)

If you’re new to Go, this section explains where things live and how they fit together.

### Folder layout

```
chat-service/
├── cmd/chat-service/       # Application entrypoint
│   └── main.go             # Connects DB, creates router and hub, starts server
├── internal/
│   ├── database/           # MongoDB connection
│   │   └── mongo.go        # NewMongoDB(ctx, config) → db, client
│   ├── model/              # Data structures (schemas)
│   │   └── types.go        # User, Chat, Message with json/bson tags
│   ├── repository/         # Reading/writing MongoDB
│   │   ├── user.go         # UserRepository: Create, GetByID, GetByUsername
│   │   └── chat.go         # ChatRepository: CreateChat, GetChatByID, CreateMessage, GetMessagesByChatID
│   └── handler/            # HTTP and WebSocket handlers
│       ├── http.go         # Health(w, r) — health check
│       └── websocket.go    # Hub, Client, ServeWS, readPump, writePump
├── go.mod
└── README.md
```

### Flow (request path)

1. **main.go** – Reads env, connects to MongoDB, creates `ChatRepository` and `Hub`, registers routes, starts `http.Server` on `:8080`.
2. **GET /health** – Handled by `handler.Health`: writes `{"status":"ok"}`.
3. **GET /ws** – Handled by `hub.ServeWS`: reads `chat_id` and `user_id` from query, upgrades to WebSocket, creates a `Client`, registers it with the `Hub`, and starts two goroutines:
   - **readPump** – Reads JSON from the client, builds a `Message`, saves it via `HubRepos.CreateMessage` (the `ChatRepository`), then broadcasts the message to all clients in that chat.
   - **writePump** – Reads from the client’s `send` channel and writes to the WebSocket; also sends ping frames to keep the connection alive.
4. **Broadcast** – When a message is saved, the hub sends it to every client in the same `chat_id` by pushing onto each client’s `send` channel.

### Go concepts used

- **Packages** – Each folder under `internal/` is one package (`database`, `model`, `repository`, `handler`). Code in `cmd/chat-service` is package `main` (the runnable package).
- **Exported names** – Types and functions that start with a capital letter are public (e.g. `NewMongoDB`, `User`, `Health`). Lowercase is package-private (e.g. `register`, `readPump`).
- **Context** – `context.Context` is passed into DB and HTTP code for cancellation and timeouts (e.g. `ctx` in `CreateMessage(ctx, m)`).
- **Interfaces** – `HubRepos` in the handler package only requires `CreateMessage(ctx, m)`. `*repository.ChatRepository` satisfies it, so the hub doesn’t depend on MongoDB directly.
- **Goroutines** – `go client.writePump()` and `go client.readPump()` run the read/write loops in the background so each WebSocket connection is handled concurrently.
- **Channels** – `client.send` is a `chan []byte`; the hub pushes messages into it and `writePump` reads from it.

### MongoDB collections (schemas)

- **users** – `_id`, `username`, `email`, `created_at`, `updated_at`
- **chats** – `_id`, `name`, `participant_ids`, `created_at`, `updated_at`
- **messages** – `_id`, `chat_id`, `sender_id`, `content`, `created_at`

Use the repository APIs to create users and chats; the WebSocket handler creates messages when clients send `content`.

---

## Changelog / recent changes

- **Comments added for newcomers** – All packages and important functions now have doc comments (the line above a type or function that starts with the name, e.g. `// Health returns ...`). Inline comments explain non-obvious steps (e.g. why we copy the client list before broadcasting, what `defer` does, how interfaces are used).
- **README updated** – This README now includes a **Project structure** section that describes the folder layout, the request path (health + WebSocket), and the Go concepts used (packages, exports, context, interfaces, goroutines, channels). Use it as a map when reading the code.
