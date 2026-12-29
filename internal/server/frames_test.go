package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	// "github.com/NebojsaJovanovic95/VISP/internal/database"
	// "github.com/NebojsaJovanovic95/VISP/internal/messaging"
	"github.com/NebojsaJovanovic95/VISP/internal/storage"
	"github.com/google/uuid"
	// amqp "github.com/rabbitmq/amqp091-go"
)

func TestReceiveFrameHandler(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("load configuration: %v", err)
	}

	integrationServer, pool := newIntegrationDependencies(t)
	db := integrationServer.db

	prefix := "frame-handler-" + uuid.NewString()
	registerTestCleanup(t, pool, prefix)

	cameraID := createTestCamera(t, ctx, pool, prefix+"-camera")

	// Mock S3-compatible object storage.
	objects := make(map[string][]byte)

	s3Server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			w.WriteHeader(http.StatusOK)

		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, "read object", http.StatusInternalServerError)
				return
			}

			objects[r.URL.Path] = body
			w.WriteHeader(http.StatusOK)

		default:
			http.Error(w, "unsupported method", http.StatusMethodNotAllowed)
		}
	}))
	defer s3Server.Close()

	objectStorage, err := storage.New(ctx, config.ObjectStorageConfig{
		Endpoint:  s3Server.URL,
		Region:    "us-east-1",
		Bucket:    "visp",
		AccessKey: "test-access-key",
		SecretKey: "test-secret-key",
	})
	if err != nil {
		t.Fatalf("create object storage client: %v", err)
	}

	server := New(
		db,
		objectStorage,
		nil,
		cfg.ImageRetentionPeriod,
		cfg.ImageRetentionCheckInterval,
	)

	metadata, err := json.Marshal(map[string]string{
		"camera_id":   cameraID,
		"captured_at": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("marshal frame metadata: %v", err)
	}

	req := newFrameMultipartRequest(
		t,
		string(metadata),
		true,
		validTestPNG(t),
		true,
	)

	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusCreated,
			rec.Code,
			rec.Body.String(),
		)
	}

	var response struct {
		ImageID string `json:"image_id"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.ImageID == "" {
		t.Fatal("expected image ID in response")
	}

	// Verify the image was persisted in PostgreSQL.
	var imageReference string
	var fileAvailable bool

	err = pool.QueryRow(ctx, `
		SELECT image_reference, file_available
		FROM images
		WHERE image_id = $1
	`, response.ImageID).Scan(&imageReference, &fileAvailable)
	if err != nil {
		t.Fatalf("retrieve persisted image: %v", err)
	}

	if !fileAvailable {
		t.Error("expected persisted image to be available")
	}

	if imageReference == "" {
		t.Fatal("expected image reference")
	}

	// Verify the image was uploaded to object storage.
	if _, exists := objects["/visp/"+imageReference]; !exists {
		t.Errorf("expected uploaded object at %q", "/visp/"+imageReference)
	}
}

func TestReceiveFrameHandlerStorageError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	server, pool := newIntegrationDependencies(t)

	prefix := "frame-storage-error-" + uuid.NewString()
	registerTestCleanup(t, pool, prefix)

	cameraID := createTestCamera(t, ctx, pool, prefix+"-camera")

	objectStorage := newTestObjectStorage(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			http.Error(w, "storage unavailable", http.StatusInternalServerError)
			return
		}

		http.Error(w, "unexpected request", http.StatusMethodNotAllowed)
	}))

	server = New(server.db, objectStorage, nil, 0, 0)

	metadata, err := json.Marshal(map[string]string{
		"camera_id":   cameraID,
		"captured_at": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("marshal frame metadata: %v", err)
	}

	req := newFrameMultipartRequest(t, string(metadata), true, validTestPNG(t), true)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusInternalServerError, rec.Code, rec.Body.String())
	}

	var imageCount int

	err = pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM images
		WHERE camera_id = $1
	`, cameraID).Scan(&imageCount)
	if err != nil {
		t.Fatalf("count persisted images: %v", err)
	}

	if imageCount != 0 {
		t.Errorf("expected no persisted images, got %d", imageCount)
	}
}

func TestReceiveFrameHandlerUnknownCamera(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	server, pool := newIntegrationDependencies(t)

	prefix := "frame-unknown-camera-" + uuid.NewString()
	registerTestCleanup(t, pool, prefix)

	objects := make(map[string][]byte)

	objectStorage := newTestObjectStorage(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, "read object", http.StatusInternalServerError)
				return
			}
			objects[r.URL.Path] = body
			w.WriteHeader(http.StatusOK)

		default:
			http.Error(w, "unexpected request", http.StatusMethodNotAllowed)
		}
	}))

	server = New(server.db, objectStorage, nil, 0, 0)

	metadata, err := json.Marshal(map[string]string{
		"camera_id":   uuid.NewString(),
		"captured_at": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("marshal frame metadata: %v", err)
	}

	var imagesBefore int
	err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM images`).Scan(&imagesBefore)
	if err != nil {
		t.Fatalf("count images before request: %v", err)
	}

	req := newFrameMultipartRequest(t, string(metadata), true, validTestPNG(t), true)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusInternalServerError, rec.Code, rec.Body.String())
	}

	if len(objects) != 1 {
		t.Errorf("expected uploaded object despite database failure, got %d objects", len(objects))
	}

	var imagesAfter int
	err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM images`).Scan(&imagesAfter)
	if err != nil {
		t.Fatalf("count images after request: %v", err)
	}

	if imagesAfter != imagesBefore {
		t.Errorf("expected no image record to be created, got %d additional records",
			imagesAfter-imagesBefore)
	}
}

func TestReceiveFrameHandlerInvalidMultipart(t *testing.T) {
	server := &Server{}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/frames",
		bytes.NewBufferString("invalid request"),
	)
	req.Header.Set("Content-Type", "application/json")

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

func TestReceiveFrameHandlerInvalidMetadata(t *testing.T) {
	tests := []struct {
		name     string
		metadata string
	}{
		{
			name:     "missing metadata",
			metadata: "",
		},
		{
			name:     "invalid JSON",
			metadata: "{invalid json}",
		},
		{
			name:     "missing camera ID",
			metadata: `{"captured_at":"2026-11-20T18:30:00Z"}`,
		},
		{
			name:     "missing capture timestamp",
			metadata: `{"camera_id":"camera-123"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := &Server{}

			var body bytes.Buffer
			writer := multipart.NewWriter(&body)

			if tt.metadata != "" {
				if err := writer.WriteField("metadata", tt.metadata); err != nil {
					t.Fatalf("write metadata: %v", err)
				}
			}

			if err := writer.Close(); err != nil {
				t.Fatalf("close multipart writer: %v", err)
			}

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/frames",
				&body,
			)
			req.Header.Set("Content-Type", writer.FormDataContentType())

			rec := httptest.NewRecorder()
			server.Router().ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf(
					"expected status %d, got %d",
					http.StatusBadRequest,
					rec.Code,
				)
			}
		})
	}
}

func TestReceiveFrameHandlerMissingImage(t *testing.T) {
	server := &Server{}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	metadata := frameMetadata{
		CameraID:   "camera-123",
		CapturedAt: time.Date(2026, 11, 20, 18, 30, 0, 0, time.UTC),
	}

	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}

	if err := writer.WriteField("metadata", string(metadataJSON)); err != nil {
		t.Fatalf("write metadata: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/frames", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d: %s",
			http.StatusBadRequest, rec.Code, rec.Body.String())
	}
}

func TestReceiveFrameHandlerInvalidImage(t *testing.T) {
	server := &Server{}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	metadata := frameMetadata{
		CameraID:   "camera-123",
		CapturedAt: time.Date(2026, 11, 20, 18, 30, 0, 0, time.UTC),
	}

	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}

	if err := writer.WriteField("metadata", string(metadataJSON)); err != nil {
		t.Fatalf("write metadata: %v", err)
	}

	imagePart, err := writer.CreateFormFile("image", "frame.png")
	if err != nil {
		t.Fatalf("create image part: %v", err)
	}

	if _, err := imagePart.Write([]byte("not a PNG image")); err != nil {
		t.Fatalf("write image: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/frames", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d: %s",
			http.StatusBadRequest, rec.Code, rec.Body.String())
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

func TestParseFrameRequest(t *testing.T) {
	tests := []struct {
		name            string
		metadata        string
		includeMetadata bool
		image           []byte
		includeImage    bool
		wantStatus      int
		wantMessage     string
	}{
		{
			name:         "missing metadata",
			includeImage: true,
			image:        validTestPNG(t),
			wantStatus:   http.StatusBadRequest,
			wantMessage:  "invalid frame metadata",
		},
		{
			name:            "invalid metadata JSON",
			metadata:        "{invalid json}",
			includeMetadata: true,
			includeImage:    true,
			image:           validTestPNG(t),
			wantStatus:      http.StatusBadRequest,
			wantMessage:     "invalid frame metadata",
		},
		{
			name:            "missing camera ID",
			metadata:        `{"captured_at":"2026-11-20T18:30:00Z"}`,
			includeMetadata: true,
			includeImage:    true,
			image:           validTestPNG(t),
			wantStatus:      http.StatusBadRequest,
			wantMessage:     "camera_id and captured_at are required",
		},
		{
			name:            "missing capture timestamp",
			metadata:        `{"camera_id":"camera-123"}`,
			includeMetadata: true,
			includeImage:    true,
			image:           validTestPNG(t),
			wantStatus:      http.StatusBadRequest,
			wantMessage:     "camera_id and captured_at are required",
		},
		{
			name:            "missing image",
			metadata:        validTestMetadata(),
			includeMetadata: true,
			wantStatus:      http.StatusBadRequest,
			wantMessage:     "image file is required",
		},
		{
			name:            "invalid image",
			metadata:        validTestMetadata(),
			includeMetadata: true,
			includeImage:    true,
			image:           []byte("not a PNG image"),
			wantStatus:      http.StatusBadRequest,
			wantMessage:     "image must be a PNG",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := newFrameMultipartRequest(
				t,
				tt.metadata,
				tt.includeMetadata,
				tt.image,
				tt.includeImage,
			)

			rec := httptest.NewRecorder()

			_, err := parseFrameRequest(rec, req)
			if err == nil {
				t.Fatal("expected parsing error")
			}

			requestErr, ok := errors.AsType[*frameRequestError](err)
			if !ok {
				t.Fatalf("expected frameRequestError, got %T", err)
			}

			if requestErr.Status != tt.wantStatus {
				t.Errorf("expected status %d, got %d",
					tt.wantStatus, requestErr.Status)
			}

			if requestErr.Message != tt.wantMessage {
				t.Errorf("expected message %q, got %q",
					tt.wantMessage, requestErr.Message)
			}
		})
	}
}

func TestParseFrameRequestInvalidMultipart(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/frames",
		bytes.NewBufferString("invalid request"),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()

	_, err := parseFrameRequest(rec, req)
	if err == nil {
		t.Fatal("expected parsing error")
	}

	requestErr, ok := errors.AsType[*frameRequestError](err)
	if !ok {
		t.Fatalf("expected frameRequestError, got %T", err)
	}

	if requestErr.Status != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d",
			http.StatusBadRequest, requestErr.Status)
	}

	if requestErr.Message != "invalid multipart request" {
		t.Errorf("unexpected error message: %q", requestErr.Message)
	}
}

func TestParseFrameRequestOversized(t *testing.T) {
	// The image alone exceeds the request size limit.
	oversizedImage := bytes.Repeat([]byte("x"), maxFrameSize)

	req := newFrameMultipartRequest(
		t,
		validTestMetadata(),
		true,
		oversizedImage,
		true,
	)

	rec := httptest.NewRecorder()

	_, err := parseFrameRequest(rec, req)
	if err == nil {
		t.Fatal("expected parsing error")
	}

	requestErr, ok := errors.AsType[*frameRequestError](err)
	if !ok {
		t.Fatalf("expected frameRequestError, got %T", err)
	}

	if requestErr.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("expected status %d, got %d",
			http.StatusRequestEntityTooLarge, requestErr.Status)
	}

	if requestErr.Message != "frame exceeds maximum allowed size" {
		t.Errorf("unexpected error message: %q", requestErr.Message)
	}
}

func TestParseFrameRequestValid(t *testing.T) {
	expectedImage := validTestPNG(t)

	req := newFrameMultipartRequest(
		t,
		validTestMetadata(),
		true,
		expectedImage,
		true,
	)

	rec := httptest.NewRecorder()

	parsed, err := parseFrameRequest(rec, req)
	if err != nil {
		t.Fatalf("parse valid frame request: %v", err)
	}

	defer parsed.ImageFile.Close()
	defer req.MultipartForm.RemoveAll()

	if parsed.Metadata.CameraID != "camera-123" {
		t.Errorf("expected camera ID %q, got %q",
			"camera-123", parsed.Metadata.CameraID)
	}

	expectedCapturedAt := time.Date(
		2026, 11, 20, 18, 30, 0, 0, time.UTC,
	)

	if !parsed.Metadata.CapturedAt.Equal(expectedCapturedAt) {
		t.Errorf("expected captured_at %s, got %s",
			expectedCapturedAt, parsed.Metadata.CapturedAt)
	}

	if parsed.ImageHeader.Filename != "frame.png" {
		t.Errorf("expected filename %q, got %q",
			"frame.png", parsed.ImageHeader.Filename)
	}

	gotImage, err := io.ReadAll(parsed.ImageFile)
	if err != nil {
		t.Fatalf("read parsed image: %v", err)
	}

	if !bytes.Equal(gotImage, expectedImage) {
		t.Error("parsed image does not match submitted image")
	}
}

func newFrameMultipartRequest(
	t *testing.T,
	metadata string,
	includeMetadata bool,
	imageData []byte,
	includeImage bool,
) *http.Request {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	if includeMetadata {
		if err := writer.WriteField("metadata", metadata); err != nil {
			t.Fatalf("write metadata: %v", err)
		}
	}

	if includeImage {
		imagePart, err := writer.CreateFormFile("image", "frame.png")
		if err != nil {
			t.Fatalf("create image part: %v", err)
		}

		if _, err := imagePart.Write(imageData); err != nil {
			t.Fatalf("write image: %v", err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/frames",
		&body,
	)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	return req
}

func validTestMetadata() string {
	return `{"camera_id":"camera-123","captured_at":"2026-11-20T18:30:00Z"}`
}

func validTestPNG(t *testing.T) []byte {
	t.Helper()

	var buf bytes.Buffer

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})

	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode test PNG: %v", err)
	}

	return buf.Bytes()
}
