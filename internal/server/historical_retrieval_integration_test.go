package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/NebojsaJovanovic95/VISP/internal/database"
)

func TestGetImagesHandler(t *testing.T) {
	server, pool := newSchedulerIntegrationDependencies(t)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	prefix := "get-images-integration-" + uuid.NewString() + "-"
	registerSchedulerIntegrationCleanup(t, pool, prefix)

	cameraID := createSchedulerTestCamera(t, ctx, pool, prefix+"camera")
	otherCameraID := createSchedulerTestCamera(t, ctx, pool, prefix+"other-camera")

	availableImageID := createSchedulerTestImage(t, ctx, pool, cameraID, time.Now().UTC())
	unavailableImageID := createSchedulerTestImage(t, ctx, pool, cameraID, time.Now().UTC().Add(-time.Minute))
	otherImageID := createSchedulerTestImage(t, ctx, pool, otherCameraID, time.Now().UTC())

	_, err := pool.Exec(ctx, `
		UPDATE images
		SET file_available = FALSE
		WHERE image_id = $1
	`, unavailableImageID)
	if err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}

	snapshot := `{"camera_name":"integration-camera","location":"test-location"}`
	_, err = pool.Exec(ctx, `
		UPDATE images
		SET camera_snapshot = $2::jsonb
		WHERE image_id = $1
	`, availableImageID, snapshot)
	if err != nil {
		t.Fatalf("update camera snapshot: %v", err)
	}

	tests := []struct {
		name          string
		query         string
		wantCount     int
		wantImageID   string
		wantAvailable *bool
		wantCameraID  string
		wantImageIDs  []string
	}{
		{
			name:          "available images",
			query:         "?camera_id=" + cameraID + "&file_available=true",
			wantCount:     1,
			wantImageID:   availableImageID,
			wantAvailable: new(true),
			wantCameraID:  cameraID,
		},
		{
			name:          "unavailable images",
			query:         "?camera_id=" + cameraID + "&file_available=false",
			wantCount:     1,
			wantImageID:   unavailableImageID,
			wantAvailable: new(false),
			wantCameraID:  cameraID,
		},
		{
			name:         "image IDs",
			query:        "?image_ids=" + availableImageID + "," + otherImageID,
			wantCount:    2,
			wantImageIDs: []string{availableImageID, otherImageID},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/images"+tt.query, nil)
			rec := httptest.NewRecorder()

			server.getImagesHandler(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d; body: %s",
					rec.Code, http.StatusOK, rec.Body.String())
			}

			if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "application/json") {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}

			var response imagesResponse
			if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
				t.Fatalf("decode response: %v", err)
			}

			if got := len(response.Images); got != tt.wantCount {
				t.Fatalf("image count = %d, want %d", got, tt.wantCount)
			}

			if len(tt.wantImageIDs) > 0 {
				gotIDs := make(map[string]bool, len(response.Images))

				for _, image := range response.Images {
					gotIDs[image.ImageID] = true
				}

				for _, wantID := range tt.wantImageIDs {
					if !gotIDs[wantID] {
						t.Errorf("response missing image ID %q", wantID)
					}
				}
			}

			if tt.wantImageID != "" {
				image := response.Images[0]

				if image.ImageID != tt.wantImageID {
					t.Errorf("image ID = %q, want %q", image.ImageID, tt.wantImageID)
				}

				if tt.wantCameraID != "" && image.CameraID != tt.wantCameraID {
					t.Errorf("camera ID = %q, want %q", image.CameraID, tt.wantCameraID)
				}

				if tt.wantAvailable != nil && image.FileAvailable != *tt.wantAvailable {
					t.Errorf("file available = %t, want %t", image.FileAvailable, *tt.wantAvailable)
				}

				if !json.Valid(image.CameraSnapshot) {
					t.Errorf("camera snapshot is not valid JSON: %s", image.CameraSnapshot)
				}
			}

			if tt.name == "available images" {
				var got map[string]string
				if err := json.Unmarshal(response.Images[0].CameraSnapshot, &got); err != nil {
					t.Fatalf("decode camera snapshot: %v", err)
				}

				if got["camera_name"] != "integration-camera" {
					t.Errorf("camera snapshot name = %q, want integration-camera", got["camera_name"])
				}
			}
		})
	}
}

func TestGetDetectionsHandler(t *testing.T) {
	server, pool := newSchedulerIntegrationDependencies(t)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	prefix := "get-detections-integration-" + uuid.NewString() + "-"
	registerSchedulerIntegrationCleanup(t, pool, prefix)
	registerInferenceResultCleanup(t, pool, prefix)

	cameraID := createSchedulerTestCamera(t, ctx, pool, prefix+"camera")
	modelID := createSchedulerTestModel(t, ctx, pool, prefix+"model")
	assignment := createSchedulerTestAssignment(
		t, ctx, pool, prefix, cameraID, modelID,
		prefix+"subscription", "5m",
	)

	capturedAt := time.Now().UTC().Add(-time.Minute)
	imageID := createSchedulerTestImage(t, ctx, pool, cameraID, capturedAt)
	taskID := createSchedulerTestTask(t, ctx, pool, assignment, imageID, capturedAt)

	detections := []database.Detection{
		{
			ClassID:    0,
			ClassName:  "person",
			Confidence: 0.95,
			XMin:       0.1,
			YMin:       0.2,
			Width:      0.3,
			Height:     0.4,
		},
		{
			ClassID:    1,
			ClassName:  "helmet",
			Confidence: 0.87,
			XMin:       0.5,
			YMin:       0.2,
			Width:      0.2,
			Height:     0.3,
		},
	}

	result := database.InferenceResult{
		TaskID:             taskID,
		Status:             "completed",
		CompletedAt:        time.Now().UTC(),
		ProcessingDuration: 420 * time.Millisecond,
		ResultMetadata:     json.RawMessage(`{"engine":"integration-test"}`),
	}

	if _, err := server.db.CreateInferenceResult(ctx, result, detections); err != nil {
		t.Fatalf("create inference result: %v", err)
	}

	req := httptest.NewRequest(
		http.MethodGet,
		fmt.Sprintf("/api/detections?camera_id=%s&model_id=%s", cameraID, modelID),
		nil,
	)
	rec := httptest.NewRecorder()

	server.getDetectionsHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s",
			rec.Code, http.StatusOK, rec.Body.String())
	}

	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}

	var response detectionsResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if got := len(response.Detections); got != len(detections) {
		t.Fatalf("detection count = %d, want %d", got, len(detections))
	}

	if got := len(response.Images); got != 1 {
		t.Fatalf("image reference count = %d, want 1", got)
	}

	for i, want := range detections {
		got := response.Detections[i]

		if got.ClassID != want.ClassID {
			t.Errorf("detection[%d] class ID = %d, want %d", i, got.ClassID, want.ClassID)
		}

		if got.ClassName != want.ClassName {
			t.Errorf("detection[%d] class name = %q, want %q", i, got.ClassName, want.ClassName)
		}

		if got.Confidence != want.Confidence {
			t.Errorf("detection[%d] confidence = %f, want %f", i, got.Confidence, want.Confidence)
		}

		if got.CameraID != cameraID {
			t.Errorf("detection[%d] camera ID = %q, want %q", i, got.CameraID, cameraID)
		}

		if got.ImageID != imageID {
			t.Errorf("detection[%d] image ID = %q, want %q", i, got.ImageID, imageID)
		}

		if got.TaskID != taskID {
			t.Errorf("detection[%d] task ID = %q, want %q", i, got.TaskID, taskID)
		}

		if !json.Valid(got.ModelSnapshot) {
			t.Errorf("detection[%d] model snapshot is not valid JSON", i)
		}

		if !json.Valid(got.SubscriptionSnapshot) {
			t.Errorf("detection[%d] subscription snapshot is not valid JSON", i)
		}
	}

	if response.Images[0].ImageID != imageID {
		t.Errorf("image reference ID = %q, want %q", response.Images[0].ImageID, imageID)
	}

	if response.Images[0].ImageReference != "frames/"+imageID+".png" {
		t.Errorf("image reference = %q, want %q",
			response.Images[0].ImageReference, "frames/"+imageID+".png")
	}
}
