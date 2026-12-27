package database

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestListDetections(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	expectedDetections := testDetections

	fixture := createInferenceResultTestFixture(t, db, prefix, expectedDetections)

	capturedAt := time.Now().UTC().Truncate(time.Microsecond)

	_, err := db.pool.Exec(ctx, `
		UPDATE images
		SET captured_at = $2
		WHERE image_id = $1
	`, fixture.ImageID, capturedAt)
	if err != nil {
		t.Fatalf("update image capture time: %v", err)
	}

	records, err := db.ListDetections(ctx, DetectionQuery{
		ModelID: fixture.ModelID,
	})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	if len(records) != len(fixture.Detections) {
		t.Fatalf("expected %d detections, got %d", len(fixture.Detections), len(records))
	}

	for i, expected := range fixture.Detections {
		actual := records[i]

		if actual.DetectionID == "" {
			t.Errorf("detection %d: expected generated detection ID", i)
		}

		if actual.ResultID != fixture.ResultID {
			t.Errorf("detection %d: expected result ID %q, got %q", i, fixture.ResultID, actual.ResultID)
		}

		if actual.ClassID != expected.ClassID {
			t.Errorf("detection %d: expected class ID %d, got %d", i, expected.ClassID, actual.ClassID)
		}

		if actual.ClassName != expected.ClassName {
			t.Errorf("detection %d: expected class name %q, got %q", i, expected.ClassName, actual.ClassName)
		}

		if actual.Confidence != expected.Confidence {
			t.Errorf("detection %d: expected confidence %f, got %f", i, expected.Confidence, actual.Confidence)
		}

		if actual.CameraID != fixture.CameraID {
			t.Errorf("detection %d: expected camera ID %q, got %q", i, fixture.CameraID, actual.CameraID)
		}

		if actual.ImageID != fixture.ImageID {
			t.Errorf("detection %d: expected image ID %q, got %q", i, fixture.ImageID, actual.ImageID)
		}

		if !actual.CapturedAt.Equal(capturedAt) {
			t.Errorf("detection %d: expected captured_at %v, got %v", i, capturedAt, actual.CapturedAt)
		}

		if actual.TaskID != fixture.TaskID {
			t.Errorf("detection %d: expected task ID %q, got %q", i, fixture.TaskID, actual.TaskID)
		}

		if actual.CameraSubscriptionID != fixture.CameraSubscriptionID {
			t.Errorf("detection %d: expected camera subscription ID %q, got %q", i, fixture.CameraSubscriptionID, actual.CameraSubscriptionID)
		}

		if actual.ModelID != fixture.ModelID {
			t.Errorf("detection %d: expected model ID %q, got %q", i, fixture.ModelID, actual.ModelID)
		}

		if actual.SubscriptionID != fixture.SubscriptionID {
			t.Errorf("detection %d: expected subscription ID %q, got %q", i, fixture.SubscriptionID, actual.SubscriptionID)
		}

		assertJSONEqual(t, "model snapshot", actual.ModelSnapshot, fixture.ModelSnapshot)
		assertJSONEqual(t, "subscription snapshot", actual.SubscriptionSnapshot, fixture.SubscriptionSnapshot)
	}
}

// No filters
func TestListDetectionsNoFilters(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-no-filters-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixture := createInferenceResultTestFixture(t, db, prefix, testDetections)

	records, err := db.ListDetections(ctx, DetectionQuery{})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	assertDetectionRecordsForFixture(t, records, fixture, testDetections)
}

// Camera ID
func TestListDetectionsByCameraID(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-camera-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixtureA := createInferenceResultTestFixture(t, db, prefix+"-a", testDetections)
	fixtureB := createInferenceResultTestFixture(t, db, prefix+"-b", testDetections)

	records, err := db.ListDetections(ctx, DetectionQuery{
		CameraID: fixtureA.CameraID,
	})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	assertDetectionRecordsForFixture(t, records, fixtureA, testDetections)
	assertNoDetectionsForResult(t, records, fixtureB.ResultID)
}

// Capture time range Tests both boundaries: From is inclusive and To is exclusive.
func TestListDetectionsByCaptureTime(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-time-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	base := time.Now().UTC().Truncate(time.Microsecond)

	before := createInferenceResultTestFixture(t, db, prefix+"-before", testDetections)
	from := createInferenceResultTestFixture(t, db, prefix+"-from", testDetections)
	inside := createInferenceResultTestFixture(t, db, prefix+"-inside", testDetections)
	to := createInferenceResultTestFixture(t, db, prefix+"-to", testDetections)

	setFixtureCapturedAt(t, ctx, db, before, base.Add(-time.Hour))
	setFixtureCapturedAt(t, ctx, db, from, base)
	setFixtureCapturedAt(t, ctx, db, inside, base.Add(time.Hour))
	setFixtureCapturedAt(t, ctx, db, to, base.Add(2*time.Hour))

	toTime := base.Add(2 * time.Hour)

	records, err := db.ListDetections(ctx, DetectionQuery{
		From: &base,
		To:   &toTime,
	})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	assertDetectionRecordsForFixture(t, records, from, testDetections)
	assertDetectionRecordsForFixture(t, records, inside, testDetections)

	assertNoDetectionsForResult(t, records, before.ResultID)
	assertNoDetectionsForResult(t, records, to.ResultID)
}

// Class ID
func TestListDetectionsByClassID(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-class-id-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixture := createInferenceResultTestFixture(t, db, prefix, testDetections)

	classID := 0

	records, err := db.ListDetections(ctx, DetectionQuery{
		ModelID: fixture.ModelID,
		ClassID: &classID,
	})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	assertDetectionRecordsForFixture(t, records, fixture, []Detection{testDetections[0]})
}

// Class name
func TestListDetectionsByClassName(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-class-name-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixture := createInferenceResultTestFixture(t, db, prefix, testDetections)

	records, err := db.ListDetections(ctx, DetectionQuery{
		ModelID:   fixture.ModelID,
		ClassName: "person",
	})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	assertDetectionRecordsForFixture(t, records, fixture, []Detection{testDetections[1]})
}

// Minimum confidence
func TestListDetectionsByMinimumConfidence(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-confidence-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixture := createInferenceResultTestFixture(t, db, prefix, testDetections)

	minConfidence := 0.9

	records, err := db.ListDetections(ctx, DetectionQuery{
		ModelID:       fixture.ModelID,
		MinConfidence: &minConfidence,
	})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	assertDetectionRecordsForFixture(t, records, fixture, []Detection{testDetections[1]})
}

// Model ID
func TestListDetectionsByModelID(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-model-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixtureA := createInferenceResultTestFixture(t, db, prefix+"-a", testDetections)
	fixtureB := createInferenceResultTestFixture(t, db, prefix+"-b", testDetections)

	records, err := db.ListDetections(ctx, DetectionQuery{
		ModelID: fixtureA.ModelID,
	})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	assertDetectionRecordsForFixture(t, records, fixtureA, testDetections)
	assertNoDetectionsForResult(t, records, fixtureB.ResultID)
}

// Subscription ID
func TestListDetectionsBySubscriptionID(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-subscription-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixtureA := createInferenceResultTestFixture(t, db, prefix+"-a", testDetections)
	fixtureB := createInferenceResultTestFixture(t, db, prefix+"-b", testDetections)

	records, err := db.ListDetections(ctx, DetectionQuery{
		SubscriptionID: fixtureA.SubscriptionID,
	})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	assertDetectionRecordsForFixture(t, records, fixtureA, testDetections)
	assertNoDetectionsForResult(t, records, fixtureB.ResultID)
}

// Combined filters
func TestListDetectionsCombinedFilters(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-combined-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fixture := createInferenceResultTestFixture(t, db, prefix, testDetections)

	capturedAt := time.Now().UTC().Truncate(time.Microsecond)
	setFixtureCapturedAt(t, ctx, db, fixture, capturedAt)

	from := capturedAt.Add(-time.Minute)
	to := capturedAt.Add(time.Minute)
	classID := 1
	minConfidence := 0.9

	records, err := db.ListDetections(ctx, DetectionQuery{
		CameraID:       fixture.CameraID,
		From:           &from,
		To:             &to,
		ClassID:        &classID,
		ClassName:      "person",
		MinConfidence:  &minConfidence,
		ModelID:        fixture.ModelID,
		SubscriptionID: fixture.SubscriptionID,
	})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	assertDetectionRecordsForFixture(t, records, fixture, []Detection{testDetections[1]})
}

// No matches
func TestListDetectionsNoMatches(t *testing.T) {
	db := newInferenceTaskTestDB(t)
	prefix := "list-detections-no-matches-test-" + uuid.NewString()
	registerTestCleanup(t, db, prefix)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	records, err := db.ListDetections(ctx, DetectionQuery{
		ModelID: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("list detections: %v", err)
	}

	if len(records) != 0 {
		t.Errorf("expected no detections, got %d", len(records))
	}
}
