package storage

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/NebojsaJovanovic95/VISP/internal/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestDeleteS3Integration(t *testing.T) {
	if os.Getenv("VISP_S3_INTEGRATION_TEST") != "true" {
		t.Skip("set VISP_S3_INTEGRATION_TEST=true to run S3 integration test")
	}

	ctx := context.Background()

	cfg := config.ObjectStorageConfig{
		Endpoint:  os.Getenv("S3_ENDPOINT"),
		Region:    os.Getenv("S3_REGION"),
		Bucket:    os.Getenv("S3_BUCKET"),
		AccessKey: os.Getenv("S3_ACCESS_KEY"),
		SecretKey: os.Getenv("S3_SECRET_KEY"),
	}

	if cfg.Endpoint == "" || cfg.Region == "" || cfg.Bucket == "" ||
		cfg.AccessKey == "" || cfg.SecretKey == "" {
		t.Fatal("S3 integration test requires all S3 configuration environment variables")
	}

	storage, err := New(ctx, cfg)
	if err != nil {
		t.Fatalf("create S3 storage: %v", err)
	}

	// Generate a small PNG image.
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	img.Set(16, 16, color.RGBA{R: 255, A: 255})

	var imageBuffer bytes.Buffer
	if err := png.Encode(&imageBuffer, img); err != nil {
		t.Fatalf("encode test image: %v", err)
	}

	// Use the same image ID and object key construction as frames.go.
	imageID := uuid.NewString()
	objectKey := "frames/" + imageID + ".png"

	_, err = storage.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      &storage.bucket,
		Key:         &objectKey,
		Body:        bytes.NewReader(imageBuffer.Bytes()),
		ContentType: new("image/png"),
	})
	if err != nil {
		t.Fatalf("upload test image %q: %v", objectKey, err)
	}

	t.Logf("uploaded test image: %s", objectKey)

	// Ensure cleanup is attempted if the test fails before deletion.
	deleted := false
	t.Cleanup(func() {
		if !deleted {
			_ = storage.Delete(ctx, objectKey)
		}
	})

	if err := storage.Delete(ctx, objectKey); err != nil {
		t.Fatalf("delete test image %q: %v", objectKey, err)
	}

	deleted = true
	t.Logf("successfully deleted test image: %s", objectKey)
}

func TestDeleteExistingS3Image(t *testing.T) {
	if os.Getenv("VISP_S3_INTEGRATION_TEST") != "true" {
		t.Skip("set VISP_S3_INTEGRATION_TEST=true")
	}

	ctx := context.Background()

	cfg := config.ObjectStorageConfig{
		Endpoint:  os.Getenv("S3_ENDPOINT"),
		Region:    os.Getenv("S3_REGION"),
		Bucket:    os.Getenv("S3_BUCKET"),
		AccessKey: os.Getenv("S3_ACCESS_KEY"),
		SecretKey: os.Getenv("S3_SECRET_KEY"),
	}

	storage, err := New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}

	imageID := "03ecee76-d689-411d-a83a-7c3f9c3ca7e6"
	objectKey := "frames/" + imageID + ".png"

	t.Logf("Deleting s3://%s/%s", cfg.Bucket, objectKey)

	if err := storage.Delete(ctx, objectKey); err != nil {
		t.Fatalf("delete failed: %v", err)
	}

	t.Log("Delete succeeded")
}
