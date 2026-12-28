package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestListCamerasRoute(t *testing.T) {
	server, pool := newIntegrationDependencies(t)

	ctx := context.Background()
	prefix := "list-cameras-" + uuid.NewString()

	registerTestCleanup(t, pool, prefix)

	cameraName := prefix + "-camera"
	cameraID := createTestCamera(t, ctx, pool, cameraName)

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

	var found bool

	for _, camera := range cameras {
		if camera.CameraID != cameraID {
			continue
		}

		found = true

		if camera.CameraName != cameraName {
			t.Errorf("expected camera name %q, got %q", cameraName, camera.CameraName)
		}

		if camera.RTSPURL == "" {
			t.Error("expected RTSP URL")
		}

		if camera.AcquisitionIntervalSeconds <= 0 {
			t.Errorf("expected positive acquisition interval, got %f",
				camera.AcquisitionIntervalSeconds)
		}
	}

	if !found {
		t.Errorf("expected camera %q in response", cameraID)
	}
}

func TestListCamerasDatabaseError(t *testing.T) {
	server, _ := newIntegrationDependencies(t)

	// Close the database to simulate a database failure.
	server.db.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/cameras", nil)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d",
			http.StatusInternalServerError, rec.Code)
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
