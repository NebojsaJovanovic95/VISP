package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/NebojsaJovanovic95/VISP/internal/database"
)

func TestListCamerasRoute(t *testing.T) {
	if os.Getenv("POSTGRES_PASSWORD") == "" {
		t.Skip("PostgreSQL environment variables are not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("load configuration: %v", err)
	}

	db, err := database.New(ctx, cfg.Database)
	if err != nil {
		t.Fatalf("connect to PostgreSQL: %v", err)
	}
	defer db.Close()

	server := New(db, nil, nil, 0, 0)

	req := httptest.NewRequest(http.MethodGet, "/api/cameras", nil)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusOK, rec.Code, rec.Body.String())
	}

	if contentType := rec.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", contentType)
	}

	var cameras []cameraResponse

	if err := json.NewDecoder(rec.Body).Decode(&cameras); err != nil {
		t.Fatalf("decode camera response: %v", err)
	}

	if cameras == nil {
		t.Fatal("expected JSON array, got nil")
	}

	for _, camera := range cameras {
		if camera.CameraID == "" {
			t.Error("expected camera ID")
		}

		if camera.CameraName == "" {
			t.Error("expected camera name")
		}

		if camera.RTSPURL == "" {
			t.Error("expected RTSP URL")
		}

		if camera.AcquisitionIntervalSeconds <= 0 {
			t.Errorf("expected positive acquisition interval, got %f",
				camera.AcquisitionIntervalSeconds)
		}
	}
}
func TestCameraStatusHandler(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{
			name:       "connected",
			body:       `{"status":"connected"}`,
			wantStatus: http.StatusOK,
		},
		{
			name:       "disconnected",
			body:       `{"status":"disconnected","error":"connection refused"}`,
			wantStatus: http.StatusOK,
		},
		{
			name:       "invalid status",
			body:       `{"status":"unknown"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid JSON",
			body:       `{"status":`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := New(nil, nil, nil, 0, 0)

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/cameras/9e6c6159-76bd-4553-8a49-5b4e1b01061c/status",
				strings.NewReader(tt.body),
			)

			rec := httptest.NewRecorder()

			server.Router().ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, rec.Code)
			}
		})
	}
}
