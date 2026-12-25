package server

import (
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/database"
)

func TestBuildImageResponse(t *testing.T) {
	capturedAt := time.Date(2026, 12, 24, 15, 30, 0, 0, time.UTC)

	image := database.Image{
		ImageID:        "image-id",
		ImageReference: "frames/image-id.png",
		CameraID:       "camera-id",
		CameraSnapshot: []byte(`{"name":"Camera 1"}`),
		CapturedAt:     capturedAt,
		FileAvailable:  true,
	}

	got := buildImageResponse(image)

	want := imageResponse{
		ImageID:        "image-id",
		ImageReference: "frames/image-id.png",
		CameraID:       "camera-id",
		CameraSnapshot: []byte(`{"name":"Camera 1"}`),
		CapturedAt:     capturedAt,
		FileAvailable:  true,
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("buildImageResponse() = %+v, want %+v", got, want)
	}
}

func TestParseImageQuery(t *testing.T) {
	from := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	fileAvailable := true

	tests := []struct {
		name    string
		target  string
		want    database.ImageQuery
		wantErr bool
	}{
		{
			name:   "empty query",
			target: "/api/images",
			want:   database.ImageQuery{},
		},
		{
			name:   "camera ID",
			target: "/api/images?camera_id=camera-id",
			want: database.ImageQuery{
				CameraID: "camera-id",
			},
		},
		{
			name:   "image IDs",
			target: "/api/images?image_ids=image-1,image-2",
			want: database.ImageQuery{
				ImageIDs: []string{"image-1", "image-2"},
			},
		},
		{
			name:   "repeated image IDs with whitespace",
			target: "/api/images?image_ids=%20image-1%20,,image-2&image_ids=image-3",
			want: database.ImageQuery{
				ImageIDs: []string{"image-1", "image-2", "image-3"},
			},
		},
		{
			name:   "timestamps",
			target: "/api/images?from=2026-12-01T10:00:00Z&to=2026-12-24T15:00:00Z",
			want: database.ImageQuery{
				From: &from,
				To:   &to,
			},
		},
		{
			name:   "file availability",
			target: "/api/images?file_available=true",
			want: database.ImageQuery{
				FileAvailable: &fileAvailable,
			},
		},
		{
			name:   "all filters",
			target: "/api/images?camera_id=camera-id&image_ids=image-1,image-2&from=2026-12-01T10:00:00Z&to=2026-12-24T15:00:00Z&file_available=true",
			want: database.ImageQuery{
				CameraID:      "camera-id",
				ImageIDs:      []string{"image-1", "image-2"},
				From:          &from,
				To:            &to,
				FileAvailable: &fileAvailable,
			},
		},
		{
			name:    "invalid from timestamp",
			target:  "/api/images?from=not-a-timestamp",
			wantErr: true,
		},
		{
			name:    "invalid to timestamp",
			target:  "/api/images?to=not-a-timestamp",
			wantErr: true,
		},
		{
			name:    "invalid file availability",
			target:  "/api/images?file_available=maybe",
			wantErr: true,
		},
		{
			name:    "multiple invalid parameters",
			target:  "/api/images?from=invalid&to=invalid&file_available=maybe",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", tt.target, nil)

			got, err := parseImageQuery(r)

			if (err != nil) != tt.wantErr {
				t.Fatalf("parseImageQuery() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr {
				return
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseImageQuery() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
