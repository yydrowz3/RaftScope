package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"kvserver-demo/internal/api"
)

func TestHealthWithoutCluster(t *testing.T) {
	handler := NewHandler()
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("health response: status=%d headers=%v body=%s", rr.Code, rr.Header(), rr.Body)
	}
	var health api.HealthResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &health); err != nil || health.Status != "ok" {
		t.Fatalf("health payload = %+v, %v", health, err)
	}

	for _, tt := range []struct {
		method, path string
		status       int
	}{
		{http.MethodPost, "/healthz", http.StatusMethodNotAllowed},
		{http.MethodGet, "/healthz/other", http.StatusNotFound},
		{http.MethodGet, "/api/state", http.StatusNotFound},
	} {
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, httptest.NewRequest(tt.method, tt.path, nil))
		if rr.Code != tt.status {
			t.Errorf("%s %s = %d; want %d", tt.method, tt.path, rr.Code, tt.status)
		}
	}
}
