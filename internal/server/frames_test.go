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
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/NebojsaJovanovic95/VISP/internal/database"
	"github.com/NebojsaJovanovic95/VISP/internal/messaging"
	"github.com/NebojsaJovanovic95/VISP/internal/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
)

func TestReceiveFrameHandler(t *testing.T) {
	if os.Getenv("POSTGRES_PASSWORD") == "" {
		t.Skip("PostgreSQL environment variables are not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cfg, err := config.LoadServer()
	if err != nil {
		t.Fatalf("load configuration: %v", err)
	}

	// Create the database connection used by the server.
	db, err := database.New(ctx, cfg.Database)
	if err != nil {
		t.Fatalf("connect to PostgreSQL: %v", err)
	}
	defer db.Close()

	// Open a separate connection for test fixture setup and verification.
	connURL := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.Database.User, cfg.Database.Password),
		Host:   net.JoinHostPort(cfg.Database.Host, cfg.Database.Port),
		Path:   cfg.Database.Name,
	}

	query := url.Values{}
	query.Set("sslmode", cfg.Database.SSLMode)
	connURL.RawQuery = query.Encode()

	testPool, err := pgxpool.New(ctx, connURL.String())
	if err != nil {
		t.Fatalf("create test database connection: %v", err)
	}
	defer testPool.Close()

	if err := testPool.Ping(ctx); err != nil {
		t.Fatalf("ping test database: %v", err)
	}

	// Create a camera for the frame submission.
	var cameraID string

	err = testPool.QueryRow(ctx, `
		INSERT INTO cameras (
			camera_name,
			rtsp_url,
			location,
			status,
			acquisition_interval
		)
		VALUES ($1, $2, $3, $4, INTERVAL '5 seconds')
		RETURNING camera_id::text
	`,
		"Frame Handler Test",
		"rtsp://localhost/test",
		"Test Location",
		"active",
	).Scan(&cameraID)
	if err != nil {
		t.Fatalf("insert test camera: %v", err)
	}

	var modelID string

	err = testPool.QueryRow(ctx, `
		INSERT INTO models (
			model_name,
			model_reference,
			model_type,
			version,
			status
		)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING model_id::text
	`,
		"Frame Handler Test Model",
		"test-model-reference",
		"object-detection",
		"1.0.0",
		"active",
	).Scan(&modelID)
	if err != nil {
		t.Fatalf("insert test model: %v", err)
	}

	var subscriptionID string

	err = testPool.QueryRow(ctx, `
		INSERT INTO subscriptions (
			subscription_name,
			model_id,
			inference_schedule,
			saving_policy,
			status,
			max_image_age
		)
		VALUES (
			$1,
			$2,
			'{"type":"interval","interval":"30s"}'::jsonb,
			'{"save_images":true}'::jsonb,
			'active',
			NULL
		)
		RETURNING subscription_id::text
	`,
		"Frame Handler Test Subscription",
		modelID,
	).Scan(&subscriptionID)
	if err != nil {
		t.Fatalf("insert test subscription: %v", err)
	}

	var cameraSubscriptionID string

	err = testPool.QueryRow(ctx, `
		INSERT INTO camera_subscriptions (
			camera_id,
			subscription_id,
			status
		)
		VALUES ($1, $2, 'active')
		RETURNING camera_subscription_id::text
	`,
		cameraID,
		subscriptionID,
	).Scan(&cameraSubscriptionID)
	if err != nil {
		t.Fatalf("insert test camera subscription: %v", err)
	}

	defer func() {
		// Inference tasks reference both images and CameraSubscriptions.
		_, err := testPool.Exec(ctx, `
			DELETE FROM inference_tasks
			WHERE camera_subscription_id = $1
		`, cameraSubscriptionID)
		if err != nil {
			t.Errorf("delete test inference tasks: %v", err)
		}

		_, err = testPool.Exec(ctx, `
			DELETE FROM images
			WHERE camera_id = $1
		`, cameraID)
		if err != nil {
			t.Errorf("delete test images: %v", err)
		}

		_, err = testPool.Exec(ctx, `
			DELETE FROM camera_subscriptions
			WHERE camera_subscription_id = $1
		`, cameraSubscriptionID)
		if err != nil {
			t.Errorf("delete test camera subscription: %v", err)
		}

		_, err = testPool.Exec(ctx, `
			DELETE FROM subscriptions
			WHERE subscription_id = $1
		`, subscriptionID)
		if err != nil {
			t.Errorf("delete test subscription: %v", err)
		}

		_, err = testPool.Exec(ctx, `
			DELETE FROM models
			WHERE model_id = $1
		`, modelID)
		if err != nil {
			t.Errorf("delete test model: %v", err)
		}

		_, err = testPool.Exec(ctx, `
			DELETE FROM cameras
			WHERE camera_id = $1
		`, cameraID)
		if err != nil {
			t.Errorf("delete test camera: %v", err)
		}
	}()

	// Store objects by their S3 object key.
	type storedObject struct {
		contentType string
		body        []byte
	}

	objects := make(map[string]storedObject)

	// Simulate the S3-compatible storage service.
	s3Server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			key := strings.TrimPrefix(r.URL.Path, "/visp/")

			switch r.Method {
			case http.MethodHead:
				if r.URL.Path != "/visp" {
					t.Errorf("expected bucket path %q, got %q", "/visp", r.URL.Path)
				}
				w.WriteHeader(http.StatusOK)

			case http.MethodPut:
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read uploaded image: %v", err)
					w.WriteHeader(http.StatusInternalServerError)
					return
				}

				objects[key] = storedObject{
					contentType: r.Header.Get("Content-Type"),
					body:        body,
				}

				w.WriteHeader(http.StatusOK)

			case http.MethodGet:
				object, exists := objects[key]
				if !exists {
					w.Header().Set("Content-Type", "application/xml")
					w.WriteHeader(http.StatusNotFound)

					_, err := io.WriteString(w,
						`<?xml version="1.0" encoding="UTF-8"?>`+
							`<Error><Code>NoSuchKey</Code>`+
							`<Message>The specified key does not exist.</Message></Error>`,
					)
					if err != nil {
						t.Errorf("write missing-object response: %v", err)
					}
					return
				}

				w.Header().Set("Content-Type", object.contentType)
				w.WriteHeader(http.StatusOK)

				if _, err := w.Write(object.body); err != nil {
					t.Errorf("write downloaded image: %v", err)
				}

			case http.MethodDelete:
				delete(objects, key)
				w.WriteHeader(http.StatusNoContent)

			default:
				t.Errorf("unexpected HTTP method: %s", r.Method)
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		},
	))
	defer s3Server.Close()

	objectStorage, err := storage.New(
		ctx,
		config.ObjectStorageConfig{
			Endpoint:  s3Server.URL,
			Region:    "us-east-1",
			Bucket:    "visp",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
		},
	)
	if err != nil {
		t.Fatalf("initialize storage: %v", err)
	}

	server := New(db, objectStorage, nil, cfg.ImageRetentionPeriod, cfg.ImageRetentionCheckInterval)

	var deliveries <-chan amqp.Delivery

	if os.Getenv("VISP_RABBITMQ_INTEGRATION_TEST") == "1" {
		rabbitMQ, err := messaging.NewRabbitMQ(cfg.RabbitMQ.URL)
		if err != nil {
			t.Fatalf("connect to RabbitMQ: %v", err)
		}
		defer rabbitMQ.Close()

		publisher, err := messaging.NewInferenceJobPublisher(rabbitMQ)
		if err != nil {
			t.Fatalf("initialize inference job publisher: %v", err)
		}
		defer publisher.Close()

		if err := publisher.DeclareModelQueue(modelID); err != nil {
			t.Fatalf("declare model queue: %v", err)
		}

		server.inferenceJobPublisher = publisher

		verificationConnection, err := amqp.Dial(cfg.RabbitMQ.URL)
		if err != nil {
			t.Fatalf("connect verification client to RabbitMQ: %v", err)
		}
		defer verificationConnection.Close()

		channel, err := verificationConnection.Channel()
		if err != nil {
			t.Fatalf("open verification channel: %v", err)
		}
		defer channel.Close()

		queueName := "visp.inference.jobs." + modelID
		consumerTag := "frame-handler-test-" + uuid.NewString()

		deliveries, err = channel.ConsumeWithContext(ctx, queueName, consumerTag, true, false, false, false, nil)
		if err != nil {
			t.Fatalf("register test consumer: %v", err)
		}

		defer func() {
			if err := channel.Cancel(consumerTag, false); err != nil {
				t.Errorf("cancel test consumer: %v", err)
			}

			if _, err := channel.QueueDelete(queueName, false, false, false); err != nil {
				t.Errorf("delete test queue: %v", err)
			}
		}()
	}

	// Construct the frame submission request.
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	metadata := frameMetadata{
		CameraID:   cameraID,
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

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})

	if err := png.Encode(imagePart, img); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/frames", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusCreated, rec.Code, rec.Body.String())
	}

	var response struct {
		ImageID string `json:"image_id"`
	}

	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.ImageID == "" {
		t.Fatal("expected image_id in response")
	}

	// Verify the object-storage upload.
	expectedKey := "frames/" + response.ImageID + ".png"

	uploadedObject, exists := objects[expectedKey]
	if !exists {
		t.Fatalf("expected object %q to exist in storage", expectedKey)
	}

	if uploadedObject.contentType != "image/png" {
		t.Errorf("expected content type %q, got %q",
			"image/png", uploadedObject.contentType)
	}

	uploadedImage := uploadedObject.body

	imageConfig, err := png.DecodeConfig(bytes.NewReader(uploadedImage))
	if err != nil {
		t.Fatalf("decode uploaded PNG: %v", err)
	}

	if imageConfig.Width != 2 || imageConfig.Height != 2 {
		t.Errorf("expected image dimensions 2x2, got %dx%d",
			imageConfig.Width, imageConfig.Height)
	}

	// Verify that the image metadata was persisted in PostgreSQL.
	var (
		gotReference     string
		gotCameraID      string
		gotCaptured      time.Time
		gotFileAvailable bool
	)

	err = testPool.QueryRow(ctx, `
		SELECT image_reference, camera_id::text, captured_at, file_available
		FROM images
		WHERE image_id = $1
	`, response.ImageID).Scan(
		&gotReference,
		&gotCameraID,
		&gotCaptured,
		&gotFileAvailable,
	)
	if err != nil {
		t.Fatalf("query persisted image: %v", err)
	}

	if gotReference != expectedKey {
		t.Errorf("expected image reference %q, got %q",
			expectedKey, gotReference)
	}

	if gotCameraID != cameraID {
		t.Errorf("expected camera ID %q, got %q",
			cameraID, gotCameraID)
	}

	if !gotFileAvailable {
		t.Error("expected image file to be available after upload")
	}

	// Verify that frame reception created an inference task.
	var taskCount int

	err = testPool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM inference_tasks
		WHERE camera_subscription_id = $1
	`, cameraSubscriptionID).Scan(&taskCount)
	if err != nil {
		t.Fatalf("count inference tasks: %v", err)
	}

	if taskCount != 1 {
		t.Fatalf("expected 1 inference task, got %d", taskCount)
	}

	var (
		taskID               string
		taskImageID          string
		taskModelID          string
		taskStatus           string
		subscriptionSnapshot []byte
		modelSnapshot        []byte
	)

	err = testPool.QueryRow(ctx, `
		SELECT
			task_id::text,
			image_id::text,
			model_id::text,
			status,
			subscription_snapshot,
			model_snapshot
		FROM inference_tasks
		WHERE camera_subscription_id = $1
	`, cameraSubscriptionID).Scan(
		&taskID,
		&taskImageID,
		&taskModelID,
		&taskStatus,
		&subscriptionSnapshot,
		&modelSnapshot,
	)
	if err != nil {
		t.Fatalf("query created inference task: %v", err)
	}

	if taskID == "" {
		t.Error("expected generated task ID")
	}

	if taskImageID != response.ImageID {
		t.Errorf("expected task image ID %q, got %q", response.ImageID, taskImageID)
	}

	if taskModelID != modelID {
		t.Errorf("expected task model ID %q, got %q", modelID, taskModelID)
	}

	expectedTaskStatus := database.InferenceTaskStatusPending
	if deliveries != nil {
		expectedTaskStatus = database.InferenceTaskStatusSubmitted
	}

	if taskStatus != expectedTaskStatus {
		t.Errorf("expected task status %q, got %q", expectedTaskStatus, taskStatus)
	}

	var gotSubscriptionSnapshot struct {
		SubscriptionID    string `json:"subscription_id"`
		SubscriptionName  string `json:"subscription_name"`
		InferenceSchedule struct {
			Type     string `json:"type"`
			Interval string `json:"interval"`
		} `json:"inference_schedule"`
		MaxImageAge *string `json:"max_image_age"`
	}

	if err := json.Unmarshal(subscriptionSnapshot, &gotSubscriptionSnapshot); err != nil {
		t.Fatalf("decode subscription snapshot: %v", err)
	}

	if gotSubscriptionSnapshot.SubscriptionID != subscriptionID {
		t.Errorf("expected subscription snapshot ID %q, got %q", subscriptionID, gotSubscriptionSnapshot.SubscriptionID)
	}

	if gotSubscriptionSnapshot.SubscriptionName != "Frame Handler Test Subscription" {
		t.Errorf("unexpected subscription snapshot name: %q", gotSubscriptionSnapshot.SubscriptionName)
	}

	if gotSubscriptionSnapshot.InferenceSchedule.Type != "interval" {
		t.Errorf("expected schedule type %q, got %q", "interval", gotSubscriptionSnapshot.InferenceSchedule.Type)
	}

	if gotSubscriptionSnapshot.InferenceSchedule.Interval != "30s" {
		t.Errorf("expected schedule interval %q, got %q", "30s", gotSubscriptionSnapshot.InferenceSchedule.Interval)
	}

	if gotSubscriptionSnapshot.MaxImageAge != nil {
		t.Errorf("expected nil max image age in snapshot, got %v", *gotSubscriptionSnapshot.MaxImageAge)
	}

	var gotModelSnapshot struct {
		ModelID        string `json:"model_id"`
		ModelName      string `json:"model_name"`
		ModelReference string `json:"model_reference"`
		ModelType      string `json:"model_type"`
		Version        string `json:"version"`
	}

	if err := json.Unmarshal(modelSnapshot, &gotModelSnapshot); err != nil {
		t.Fatalf("decode model snapshot: %v", err)
	}

	if gotModelSnapshot.ModelID != modelID {
		t.Errorf("expected model snapshot ID %q, got %q", modelID, gotModelSnapshot.ModelID)
	}

	if gotModelSnapshot.ModelReference != "test-model-reference" {
		t.Errorf("unexpected model reference in snapshot: %q", gotModelSnapshot.ModelReference)
	}

	if gotModelSnapshot.Version != "1.0.0" {
		t.Errorf("expected model version %q, got %q", "1.0.0", gotModelSnapshot.Version)
	}

	if deliveries != nil {
		select {
		case delivery, ok := <-deliveries:
			if !ok {
				t.Fatal("inference job delivery channel closed unexpectedly")
			}

			var got messaging.InferenceJob
			if err := json.Unmarshal(delivery.Body, &got); err != nil {
				t.Fatalf("decode inference job: %v", err)
			}

			expectedJob := messaging.InferenceJob{
				TaskID:         taskID,
				ModelID:        modelID,
				ImageReference: expectedKey,
			}

			if got != expectedJob {
				t.Errorf("unexpected inference job: got %+v, want %+v", got, expectedJob)
			}

			if delivery.Exchange != "visp.inference.jobs" {
				t.Errorf("unexpected exchange: %q", delivery.Exchange)
			}

			if delivery.RoutingKey != modelID {
				t.Errorf("expected routing key %q, got %q", modelID, delivery.RoutingKey)
			}

			if delivery.CorrelationId != taskID {
				t.Errorf("expected correlation ID %q, got %q", taskID, delivery.CorrelationId)
			}

		case <-ctx.Done():
			t.Fatalf("timed out waiting for inference job: %v", ctx.Err())
		}
	}

	// Verify that the image can be retrieved.
	imageReq := httptest.NewRequest(http.MethodGet, "/api/images/"+response.ImageID, nil)

	imageRec := httptest.NewRecorder()
	server.Router().ServeHTTP(imageRec, imageReq)

	if imageRec.Code != http.StatusOK {
		t.Fatalf("expected status %d when retrieving image, got %d: %s", http.StatusOK, imageRec.Code, imageRec.Body.String())
	}

	if got := imageRec.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("expected content type %q, got %q", "image/png", got)
	}

	if !bytes.Equal(imageRec.Body.Bytes(), uploadedImage) {
		t.Error("retrieved image does not match uploaded image")
	}

	// Simulate an image that is still marked available in the database
	// but no longer exists in object storage.
	delete(objects, expectedKey)

	expiredReq := httptest.NewRequest(
		http.MethodGet,
		"/api/images/"+response.ImageID,
		nil,
	)

	expiredRec := httptest.NewRecorder()
	server.Router().ServeHTTP(expiredRec, expiredReq)

	if expiredRec.Code != http.StatusGone {
		t.Fatalf(
			"expected status %d for expired image, got %d: %s",
			http.StatusGone,
			expiredRec.Code,
			expiredRec.Body.String(),
		)
	}

	// Verify that the missing object caused the database record
	// to be marked unavailable.
	var fileAvailable bool

	err = testPool.QueryRow(ctx, `
		SELECT file_available
		FROM images
		WHERE image_id = $1
	`, response.ImageID).Scan(&fileAvailable)
	if err != nil {
		t.Fatalf("query image availability: %v", err)
	}

	if fileAvailable {
		t.Error("expected image to be marked unavailable after missing object")
	}

	// Mark the physical image as unavailable while retaining its metadata.
	commandTag, err := testPool.Exec(ctx, `
		UPDATE images
		SET file_available = FALSE
		WHERE image_id = $1
	`, response.ImageID)
	if err != nil {
		t.Fatalf("mark image unavailable: %v", err)
	}
	if commandTag.RowsAffected() != 1 {
		t.Fatalf("expected to update one image, updated %d", commandTag.RowsAffected())
	}

	unavailableReq := httptest.NewRequest(
		http.MethodGet,
		"/api/images/"+response.ImageID,
		nil,
	)

	unavailableRec := httptest.NewRecorder()
	server.Router().ServeHTTP(unavailableRec, unavailableReq)

	if unavailableRec.Code != http.StatusGone {
		t.Errorf("expected status %d for unavailable image, got %d: %s",
			http.StatusGone, unavailableRec.Code, unavailableRec.Body.String())
	}

	missingImageID := uuid.NewString()

	missingReq := httptest.NewRequest(
		http.MethodGet,
		"/api/images/"+missingImageID,
		nil,
	)

	missingRec := httptest.NewRecorder()
	server.Router().ServeHTTP(missingRec, missingReq)

	if missingRec.Code != http.StatusNotFound {
		t.Errorf(
			"expected status %d for missing image, got %d",
			http.StatusNotFound,
			missingRec.Code,
		)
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
