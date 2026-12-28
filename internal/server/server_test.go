package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	healthHandler(rec, req)

	assertHealthResponse(t, rec)
}

func TestHealthRoute(t *testing.T) {
	server := New(nil, nil, nil, 0, 0)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	assertHealthResponse(t, rec)
}

func TestHeartbeatHandler(t *testing.T) {
	server := New(nil, nil, nil, 0, 0)

	req := httptest.NewRequest(http.MethodPost, "/api/heartbeat", nil)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
}
