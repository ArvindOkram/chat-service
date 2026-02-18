// Command chat-service is the entrypoint: it connects to MongoDB, sets up routes, and runs the HTTP server.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"chat-service/internal/database"
	"chat-service/internal/handler"
	"chat-service/internal/repository"

	"github.com/gorilla/mux"
)

func main() {
	ctx := context.Background()

	// Read config from environment; use defaults if not set.
	uri := os.Getenv("MONGODB_URI")
	if uri == "" {
		uri = "mongodb://localhost:27017"
	}
	dbName := os.Getenv("MONGODB_DATABASE")
	if dbName == "" {
		dbName = "chat"
	}

	// Connect to MongoDB. defer ensures we disconnect when main exits.
	db, client, err := database.NewMongoDB(ctx, database.Config{URI: uri, Database: dbName})
	if err != nil {
		log.Fatalf("mongodb: %v", err)
	}
	defer func() {
		if err := client.Disconnect(ctx); err != nil {
			log.Printf("mongo disconnect: %v", err)
		}
	}()

	// Create the chat repository (saves messages) and the WebSocket hub (broadcasts to clients).
	chatRepo := repository.NewChatRepository(db)
	hub := handler.NewHub(chatRepo)

	// Register routes: /health for health checks, /ws for WebSocket.
	r := mux.NewRouter()
	r.HandleFunc("/health", handler.Health).Methods(http.MethodGet)
	r.HandleFunc("/ws", hub.ServeWS)

	srv := &http.Server{Addr: ":8080", Handler: r}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	log.Println("chat-service listening on :8080 (GET /health, GET /ws?chat_id=&user_id=)")

	// Block until we receive SIGINT (Ctrl+C) or SIGTERM; then shut down the server gracefully.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
