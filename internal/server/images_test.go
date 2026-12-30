package server

import (
	"net/http"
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
		t.Errorf("expected %+v, got %+v", want, got)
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
			name:   "camera id",
			target: "/api/images?camera_id=camera-1",
			want: database.ImageQuery{
				CameraID: "camera-1",
			},
		},
		{
			name:   "image ids",
			target: "/api/images?image_ids=image-1,image-2",
			want: database.ImageQuery{
				ImageIDs: []string{"image-1", "image-2"},
			},
		},
		{
			name:   "repeated image ids with whitespace and empty entries",
			target: "/api/images?image_ids=image-1,%20image-2,&image_ids=image-3",
			want: database.ImageQuery{
				ImageIDs: []string{"image-1", "image-2", "image-3"},
			},
		},
		{
			name:   "from and to",
			target: "/api/images?from=2026-12-01T10:00:00Z&to=2026-12-24T15:00:00Z",
			want: database.ImageQuery{
				From: &from,
				To:   &to,
			},
		},
		{
			name:   "file available",
			target: "/api/images?file_available=true",
			want: database.ImageQuery{
				FileAvailable: &fileAvailable,
			},
		},
		{
			name: "all filters",
			target: "/api/images?camera_id=camera-1" +
				"&image_ids=image-1,image-2" +
				"&from=2026-12-01T10:00:00Z" +
				"&to=2026-12-24T15:00:00Z" +
				"&file_available=true",
			want: database.ImageQuery{
				CameraID:      "camera-1",
				ImageIDs:      []string{"image-1", "image-2"},
				From:          &from,
				To:            &to,
				FileAvailable: &fileAvailable,
			},
		},
		{
			name:    "invalid from",
			target:  "/api/images?from=invalid",
			wantErr: true,
		},
		{
			name:    "invalid to",
			target:  "/api/images?to=invalid",
			wantErr: true,
		},
		{
			name:    "invalid file available",
			target:  "/api/images?file_available=invalid",
			wantErr: true,
		},
		{
			name:    "multiple invalid parameters",
			target:  "/api/images?from=invalid&to=invalid&file_available=invalid",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)

			got, err := parseImageQuery(req)

			if (err != nil) != tt.wantErr {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}

			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("expected %+v, got %+v", tt.want, got)
			}
		})
	}
}

func TestGetImageHandlerInvalidID(t *testing.T) {
	server := &Server{}

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/images/invalid-id",
		nil,
	)

	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf(
			"expected status %d, got %d",
			http.StatusBadRequest,
			rec.Code,
		)
	}
}
