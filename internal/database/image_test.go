package database

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestCreateImage(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "create-image-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cameraName := prefix + "camera"
	cameraID := createTestCamera(t, db, cameraName)

	imageID := uuid.NewString()
	imageReference := "frames/" + imageID + ".png"
	capturedAt := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)

	err := db.CreateImage(ctx, imageID, imageReference, cameraID, capturedAt)
	if err != nil {
		t.Fatalf("create image: %v", err)
	}

	image, err := db.GetImage(ctx, imageID)
	if err != nil {
		t.Fatalf("get created image: %v", err)
	}

	if image.ImageID != imageID {
		t.Errorf("expected image ID %q, got %q", imageID, image.ImageID)
	}

	if image.ImageReference != imageReference {
		t.Errorf("expected image reference %q, got %q",
			imageReference, image.ImageReference)
	}

	if image.CameraID != cameraID {
		t.Errorf("expected camera ID %q, got %q", cameraID, image.CameraID)
	}

	if !image.CapturedAt.Equal(capturedAt) {
		t.Errorf("expected captured_at %v, got %v", capturedAt, image.CapturedAt)
	}

	if !image.FileAvailable {
		t.Error("expected file_available to default to true")
	}

	var snapshot map[string]any
	if err := json.Unmarshal(image.CameraSnapshot, &snapshot); err != nil {
		t.Fatalf("decode camera snapshot: %v", err)
	}

	if snapshot["camera_name"] != cameraName {
		t.Errorf("expected camera snapshot name %q, got %v",
			cameraName, snapshot["camera_name"])
	}
}

func TestCreateImageRequiresExistingCamera(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	imageID := uuid.NewString()
	cameraID := uuid.NewString()

	err := db.CreateImage(
		ctx,
		imageID,
		"frames/"+imageID+".png",
		cameraID,
		time.Now(),
	)
	if err == nil {
		t.Fatal("expected an error for a nonexistent camera")
	}
}

func TestGetImage(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "get-image-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cameraID := createTestCamera(t, db, prefix+"camera")

	imageID := createTestImage(
		t,
		db,
		prefix,
		cameraID,
		time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC),
	)

	image, err := db.GetImage(ctx, imageID)
	if err != nil {
		t.Fatalf("get image: %v", err)
	}

	if image.ImageID != imageID {
		t.Errorf("expected image ID %q, got %q", imageID, image.ImageID)
	}

	if image.ImageReference != prefix+imageID+".png" {
		t.Errorf("expected image reference %q, got %q",
			prefix+imageID+".png", image.ImageReference)
	}

	if image.CameraID != cameraID {
		t.Errorf("expected camera ID %q, got %q", cameraID, image.CameraID)
	}

	if !image.FileAvailable {
		t.Error("expected image file to be available after creation")
	}

	if !image.CapturedAt.Equal(time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("unexpected captured_at: %v", image.CapturedAt)
	}

	var snapshot map[string]any
	if err := json.Unmarshal(image.CameraSnapshot, &snapshot); err != nil {
		t.Fatalf("decode camera snapshot: %v", err)
	}

	if snapshot["camera_name"] != prefix+"camera" {
		t.Errorf("unexpected camera snapshot: %v", snapshot)
	}
}

func TestGetImageNotFound(t *testing.T) {
	db := newInferenceTaskTestDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	imageID := uuid.NewString()

	_, err := db.GetImage(ctx, imageID)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows, got %v", err)
	}
}

func TestMarkImageUnavailable(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "mark-image-unavailable-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cameraID := createTestCamera(t, db, prefix+"camera")

	capturedAt := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	imageID := createTestImage(t, db, prefix, cameraID, capturedAt)

	if err := db.MarkImageUnavailable(ctx, imageID); err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}

	image, err := db.GetImage(ctx, imageID)
	if err != nil {
		t.Fatalf("get image: %v", err)
	}

	if image.FileAvailable {
		t.Error("expected image file to be unavailable")
	}

	if image.ImageID != imageID {
		t.Errorf("expected image ID %q, got %q", imageID, image.ImageID)
	}

	if image.CameraID != cameraID {
		t.Errorf("expected camera ID %q, got %q", cameraID, image.CameraID)
	}

	if !image.CapturedAt.Equal(capturedAt) {
		t.Errorf("expected captured_at %v, got %v", capturedAt, image.CapturedAt)
	}
}

func TestListImagesEligibleForRetention(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "retention-images-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cameraID := createTestCamera(t, db, prefix+"camera")

	cutoff := time.Now().UTC().Truncate(time.Microsecond).Add(-24 * time.Hour)

	oldImageID := createTestImage(t, db, prefix, cameraID, cutoff.Add(-time.Hour))
	recentImageID := createTestImage(t, db, prefix, cameraID, cutoff.Add(time.Hour))
	unavailableImageID := createTestImage(t, db, prefix, cameraID, cutoff.Add(-2*time.Hour))

	if err := db.MarkImageUnavailable(ctx, unavailableImageID); err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}

	images, err := db.ListImagesEligibleForRetention(ctx, cutoff)
	if err != nil {
		t.Fatalf("list images eligible for retention: %v", err)
	}

	var foundOldImage bool

	for _, image := range images {
		switch image.ImageID {
		case oldImageID:
			foundOldImage = true

			if !image.FileAvailable {
				t.Error("expected eligible image file to be available")
			}

			if !image.CapturedAt.Equal(cutoff.Add(-time.Hour)) {
				t.Errorf("expected captured_at %v, got %v",
					cutoff.Add(-time.Hour), image.CapturedAt)
			}

			if image.ImageReference != prefix+oldImageID+".png" {
				t.Errorf("unexpected image reference: %q", image.ImageReference)
			}

		case recentImageID:
			t.Error("recent image should not be eligible for retention")

		case unavailableImageID:
			t.Error("unavailable image should not be eligible for retention")
		}
	}

	if !foundOldImage {
		t.Error("expected old image to be eligible for retention")
	}
}

// Tests retrieval of images from database.
func TestListImages(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-images-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cameraA := createTestCamera(t, db, prefix+"camera-a")
	cameraB := createTestCamera(t, db, prefix+"camera-b")

	baseTime := time.Now().UTC().Truncate(time.Microsecond).Add(-4 * time.Hour)

	imageAOld := createTestImage(t, db, prefix, cameraA, baseTime)
	imageARecent := createTestImage(t, db, prefix, cameraA, baseTime.Add(time.Hour))
	imageAUnavailable := createTestImage(t, db, prefix, cameraA, baseTime.Add(2*time.Hour))
	imageBRecent := createTestImage(t, db, prefix, cameraB, baseTime.Add(3*time.Hour))

	if err := db.MarkImageUnavailable(ctx, imageAUnavailable); err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}

	from := baseTime.Add(time.Hour)
	to := baseTime.Add(3 * time.Hour)
	unavailable := false

	tests := []struct {
		name  string
		query ImageQuery
		want  []string
	}{
		{
			name: "image IDs",
			query: ImageQuery{
				ImageIDs: []string{imageAOld, imageBRecent},
			},
			want: []string{imageBRecent, imageAOld},
		},
		{
			name: "camera ID",
			query: ImageQuery{
				CameraID: cameraA,
			},
			want: []string{
				imageAUnavailable,
				imageARecent,
				imageAOld,
			},
		},
		{
			name: "capture time range",
			query: ImageQuery{
				CameraID: cameraA,
				From:     &from,
				To:       &to,
			},
			want: []string{imageAUnavailable, imageARecent},
		},
		{
			name: "file availability",
			query: ImageQuery{
				CameraID:      cameraA,
				FileAvailable: &unavailable,
			},
			want: []string{imageAUnavailable},
		},
		{
			name: "empty image IDs with other filters",
			query: ImageQuery{
				ImageIDs: []string{},
				CameraID: cameraA,
				From:     &from,
			},
			want: []string{
				imageAUnavailable,
				imageARecent,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			images, err := db.ListImages(ctx, test.query)
			if err != nil {
				t.Fatalf("list images: %v", err)
			}

			if len(images) != len(test.want) {
				t.Fatalf("expected %d images, got %d", len(test.want), len(images))
			}

			for i, expectedID := range test.want {
				if images[i].ImageID != expectedID {
					t.Errorf(
						"image %d: expected ID %q, got %q",
						i,
						expectedID,
						images[i].ImageID,
					)
				}
			}
		})
	}

	images, err := db.ListImages(ctx, ImageQuery{
		ImageIDs: []string{imageARecent},
	})
	if err != nil {
		t.Fatalf("list image metadata: %v", err)
	}

	if len(images) != 1 {
		t.Fatalf("expected 1 image, got %d", len(images))
	}

	image := images[0]

	if image.ImageReference != prefix+imageARecent+".png" {
		t.Errorf("expected image reference %q, got %q",
			prefix+imageARecent+".png", image.ImageReference)
	}

	if image.CameraID != cameraA {
		t.Errorf("expected camera ID %q, got %q", cameraA, image.CameraID)
	}

	if !image.CapturedAt.Equal(baseTime.Add(time.Hour)) {
		t.Errorf("expected captured_at %v, got %v",
			baseTime.Add(time.Hour), image.CapturedAt)
	}

	if !image.FileAvailable {
		t.Error("expected image file to be available")
	}

	if len(image.CameraSnapshot) == 0 {
		t.Error("expected camera snapshot")
	}
}
