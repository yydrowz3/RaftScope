// Package httpapi owns HTTP routing. Business routes are added in plan 04.
package httpapi

import (
	"encoding/json"
	"net/http"

	"kvserver-demo/internal/api"
)

// NewHandler needs no cluster, leader or admin configuration: liveness remains
// available during partitions and before the cluster is implemented.
func NewHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(api.HealthResponse{Status: "ok"})
	})
	return mux
}
