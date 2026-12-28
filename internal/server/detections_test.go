package server

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/database"
)

func TestBuildDetectionsResponse(t *testing.T) {
	records := []database.DetectionRecord{
		{
			ImageID:        "image-1",
			ImageReference: "frames/image-1.png",
		},
		{
			ImageID:        "image-2",
			ImageReference: "frames/image-2.png",
		},
		{
			ImageID:        "image-1",
			ImageReference: "frames/image-1.png",
		},
	}

	got := buildDetectionsResponse(records)

	want := detectionsResponse{
		Detections: records,
		Images: []imageReference{
			{
				ImageID:        "image-1",
				ImageReference: "frames/image-1.png",
			},
			{
				ImageID:        "image-2",
				ImageReference: "frames/image-2.png",
			},
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("buildDetectionsResponse() = %+v, want %+v", got, want)
	}
}

func TestBuildDetectionsResponseEmpty(t *testing.T) {
	got := buildDetectionsResponse(nil)

	want := detectionsResponse{
		Detections: nil,
		Images:     []imageReference{},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("buildDetectionsResponse() = %+v, want %+v", got, want)
	}
}

func TestParseDetectionQuery(t *testing.T) {
	from := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	classID := 2
	minConfidence := 0.75

	tests := []struct {
		name    string
		target  string
		want    database.DetectionQuery
		wantErr bool
	}{
		{
			name:   "empty query",
			target: "/api/detections",
			want:   database.DetectionQuery{},
		},
		{
			name:   "string filters",
			target: "/api/detections?camera_id=camera-1&class_name=person&model_id=model-1&subscription_id=subscription-1",
			want: database.DetectionQuery{
				CameraID:       "camera-1",
				ClassName:      "person",
				ModelID:        "model-1",
				SubscriptionID: "subscription-1",
			},
		},
		{
			name:   "timestamps",
			target: "/api/detections?from=2026-12-01T10:00:00Z&to=2026-12-24T15:00:00Z",
			want: database.DetectionQuery{
				From: &from,
				To:   &to,
			},
		},
		{
			name:   "numeric filters",
			target: "/api/detections?class_id=2&min_confidence=0.75",
			want: database.DetectionQuery{
				ClassID:       &classID,
				MinConfidence: &minConfidence,
			},
		},
		{
			name: "all filters",
			target: "/api/detections?camera_id=camera-1" +
				"&class_name=person" +
				"&model_id=model-1" +
				"&subscription_id=subscription-1" +
				"&from=2026-12-01T10:00:00Z" +
				"&to=2026-12-24T15:00:00Z" +
				"&class_id=2" +
				"&min_confidence=0.75",
			want: database.DetectionQuery{
				CameraID:       "camera-1",
				ClassName:      "person",
				ModelID:        "model-1",
				SubscriptionID: "subscription-1",
				From:           &from,
				To:             &to,
				ClassID:        &classID,
				MinConfidence:  &minConfidence,
			},
		},
		{
			name:    "invalid from timestamp",
			target:  "/api/detections?from=invalid",
			wantErr: true,
		},
		{
			name:    "invalid to timestamp",
			target:  "/api/detections?to=invalid",
			wantErr: true,
		},
		{
			name:    "invalid class ID",
			target:  "/api/detections?class_id=person",
			wantErr: true,
		},
		{
			name:    "invalid minimum confidence",
			target:  "/api/detections?min_confidence=high",
			wantErr: true,
		},
		{
			name:    "multiple invalid parameters",
			target:  "/api/detections?from=invalid&class_id=person&min_confidence=high",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)

			got, err := parseDetectionQuery(req)

			if (err != nil) != tt.wantErr {
				t.Fatalf(
					"parseDetectionQuery() error = %v, wantErr %v",
					err,
					tt.wantErr,
				)
			}

			if tt.wantErr {
				return
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseDetectionQuery() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
