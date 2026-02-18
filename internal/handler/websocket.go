// Package handler — WebSocket hub and client logic live in this file.
package handler

import (
	"context"
	"chat-service/internal/model"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Timeouts and limits for the WebSocket connection.
const (
	writeWait      = 10 * time.Second  // max time to write a message to the client
	pongWait       = 60 * time.Second  // time to wait for pong before considering connection dead
	pingPeriod     = (pongWait * 9) / 10 // send ping a bit earlier than pong timeout
	maxMessageSize = 512               // max size of one incoming message in bytes
)

// upgrader upgrades an HTTP request to a WebSocket connection.
// CheckOrigin returning true allows any origin; in production you'd validate the request origin.
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // allow all origins; restrict in production
	},
}

// Client represents one browser/app connected via WebSocket to a specific chat.
// send is a channel: the hub pushes messages here and writePump sends them to the connection.
type Client struct {
	hub    *Hub
	conn   *websocket.Conn
	send   chan []byte
	userID string
	chatID string
}

// Hub keeps track of all connected clients per chat and broadcasts messages to the right room.
// mu is a read-write mutex so multiple goroutines can safely access the chats map.
// chats maps chatID -> set of *Client (using empty struct as set value is a common Go pattern).
type Hub struct {
	mu    sync.RWMutex
	chats map[string]map[*Client]struct{} // chatID -> set of clients
	repos HubRepos
}

// HubRepos is an interface so the hub can save messages without depending on a concrete repository.
// Any type that has CreateMessage with this signature satisfies the interface (e.g. *repository.ChatRepository).
type HubRepos interface {
	CreateMessage(ctx context.Context, m *model.Message) error
}

// NewHub creates a new Hub. Pass a ChatRepository (or any HubRepos) so messages are persisted.
func NewHub(repos HubRepos) *Hub {
	return &Hub{
		chats: make(map[string]map[*Client]struct{}),
		repos: repos,
	}
}

// Run is reserved for future use (e.g. a background goroutine). Currently we only broadcast on demand.
func (h *Hub) Run() {}

// register adds the client to the hub's list for its chat. Must hold mu.
func (h *Hub) register(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.chats[client.chatID] == nil {
		h.chats[client.chatID] = make(map[*Client]struct{})
	}
	h.chats[client.chatID][client] = struct{}{}
}

// unregister removes the client and closes its send channel so writePump exits.
func (h *Hub) unregister(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if m, ok := h.chats[client.chatID]; ok {
		delete(m, client)
		if len(m) == 0 {
			delete(h.chats, client.chatID)
		}
	}
	close(client.send)
}

// BroadcastToChat sends the same message to every client in the given chat.
// We copy the client list under the read lock, then send without holding the lock to avoid deadlock.
// If a client's send channel is full, we remove that client (they're slow or disconnected).
func (h *Hub) BroadcastToChat(chatID string, message []byte) {
	h.mu.RLock()
	clients := h.chats[chatID]
	var list []*Client
	for c := range clients {
		list = append(list, c)
	}
	h.mu.RUnlock()
	for _, c := range list {
		select {
		case c.send <- message:
			// sent
		default:
			h.mu.Lock()
			delete(h.chats[chatID], c)
			close(c.send)
			h.mu.Unlock()
		}
	}
}

// readPump runs in a goroutine and reads messages from the WebSocket.
// For each JSON with "content", we build a Message, save it via the repository, and broadcast to the chat.
// We use SetReadDeadline and pong handler to detect dead connections; when ReadMessage fails we break and defer unregisters the client.
func (c *Client) readPump() {
	defer func() {
		c.hub.unregister(c)
		_ = c.conn.Close()
	}()
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("ws read error: %v", err)
			}
			break
		}
		var payload struct {
			Content string `json:"content"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			continue
		}
		msg := model.Message{
			ChatID:    c.chatID,
			SenderID:  c.userID,
			Content:   payload.Content,
			CreatedAt: time.Now().UTC(),
		}
		if c.hub.repos != nil {
			_ = c.hub.repos.CreateMessage(context.Background(), &msg)
		}
		out, _ := json.Marshal(msg)
		c.hub.BroadcastToChat(c.chatID, out)
	}
}

// writePump runs in a goroutine and writes messages from the send channel to the WebSocket.
// It also sends periodic ping frames to keep the connection alive. When send is closed (unregister), we send a close frame and return.
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()
	for {
		select {
		case message, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, nil)
				return
			}
			w, err := c.conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			_, _ = w.Write(message)
			if err := w.Close(); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// ServeWS is the HTTP handler for GET /ws. It requires query params chat_id and user_id.
// It upgrades the connection to WebSocket, creates a Client, registers it with the Hub, and starts readPump and writePump in goroutines.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	chatID := r.URL.Query().Get("chat_id")
	userID := r.URL.Query().Get("user_id")
	if chatID == "" || userID == "" {
		http.Error(w, "chat_id and user_id required", http.StatusBadRequest)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade: %v", err)
		return
	}
	client := &Client{hub: h, conn: conn, send: make(chan []byte, 256), userID: userID, chatID: chatID}
	h.register(client)
	go client.writePump()
	go client.readPump()
}
