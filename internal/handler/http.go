// Package handler contains HTTP and WebSocket handlers (see also websocket.go).
package handler

import (
	"encoding/json"
	"net/http"
)

// Health is an HTTP handler that returns 200 OK and a JSON body {"status":"ok"}.
// Use it for health checks (e.g. load balancers, Kubernetes). The second parameter
// is the request; we use _ because we don't use it (Go requires named params).
func Health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
