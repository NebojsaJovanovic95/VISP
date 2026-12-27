package database

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestListCameras(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-cameras-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cameraName := prefix + "-camera"
	cameraID := createTestCamera(t, db, cameraName)

	_, err := db.pool.Exec(ctx, `
		UPDATE cameras
		SET
			rtsp_url = $1,
			location = $2,
			status = $3,
			acquisition_interval = INTERVAL '7 seconds'
		WHERE camera_id = $4
	`,
		"rtsp://localhost/test",
		"Test Location",
		"active",
		cameraID,
	)
	if err != nil {
		t.Fatalf("update test camera: %v", err)
	}

	cameras, err := db.ListCameras(ctx)
	if err != nil {
		t.Fatalf("list cameras: %v", err)
	}

	var found *CameraConfig

	for i := range cameras {
		if cameras[i].CameraID == cameraID {
			found = &cameras[i]
			break
		}
	}

	if found == nil {
		t.Fatal("expected test camera in camera list")
	}

	if found.CameraName != cameraName {
		t.Errorf("expected camera name %q, got %q", cameraName, found.CameraName)
	}

	if found.RTSPURL != "rtsp://localhost/test" {
		t.Errorf("unexpected RTSP URL: %q", found.RTSPURL)
	}

	if found.Location == nil || *found.Location != "Test Location" {
		t.Errorf("unexpected location: %v", found.Location)
	}

	if found.Status != "active" {
		t.Errorf("expected status %q, got %q", "active", found.Status)
	}

	if found.AcquisitionIntervalSeconds != 7 {
		t.Errorf("expected acquisition interval 7 seconds, got %f",
			found.AcquisitionIntervalSeconds)
	}
}

func TestCameraExists(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "camera-exists-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cameraID := createTestCamera(t, db, prefix+"-camera")

	exists, err := db.CameraExists(ctx, cameraID)
	if err != nil {
		t.Fatalf("check existing camera: %v", err)
	}
	if !exists {
		t.Error("expected camera to exist")
	}

	exists, err = db.CameraExists(ctx, uuid.NewString())
	if err != nil {
		t.Fatalf("check nonexistent camera: %v", err)
	}
	if exists {
		t.Error("expected camera not to exist")
	}
}
