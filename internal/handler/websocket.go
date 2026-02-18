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

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 512
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // allow all origins; restrict in production
	},
}

// Client is a WebSocket client in a chat.
type Client struct {
	hub    *Hub
	conn   *websocket.Conn
	send   chan []byte
	userID string
	chatID string
}

// Hub holds registered clients per chat and broadcasts messages.
type Hub struct {
	mu      sync.RWMutex
	chats   map[string]map[*Client]struct{} // chatID -> set of clients
	repos   HubRepos
}

// HubRepos provides persistence for the hub.
type HubRepos interface {
	CreateMessage(ctx context.Context, m *model.Message) error
}

// NewHub creates a new Hub.
func NewHub(repos HubRepos) *Hub {
	return &Hub{
		chats: make(map[string]map[*Client]struct{}),
		repos: repos,
	}
}

// Run starts the hub (no-op for now; we use broadcast only).
func (h *Hub) Run() {}

func (h *Hub) register(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.chats[client.chatID] == nil {
		h.chats[client.chatID] = make(map[*Client]struct{})
	}
	h.chats[client.chatID][client] = struct{}{}
}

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

// BroadcastToChat sends a message to all clients in the chat.
func (h *Hub) BroadcastToChat(chatID string, message []byte) {
	h.mu.RLock()
	clients := h.chats[chatID]
	// copy refs so we don't hold lock while writing
	var list []*Client
	for c := range clients {
		list = append(list, c)
	}
	h.mu.RUnlock()
	for _, c := range list {
		select {
		case c.send <- message:
		default:
			h.mu.Lock()
			delete(h.chats[chatID], c)
			close(c.send)
			h.mu.Unlock()
		}
	}
}

// readPump reads from the WebSocket and persists + broadcasts messages.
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

// writePump sends messages from the hub to the WebSocket.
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

// ServeWS upgrades the request to WebSocket and joins the client to a chat.
// Query params: chat_id, user_id.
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
