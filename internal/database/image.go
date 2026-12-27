package database

import (
	"context"
	"fmt"
	"time"
)

// Image represents a stored image and its associated metadata.
type Image struct {
	ImageID        string
	ImageReference string
	CameraID       string
	CameraSnapshot []byte
	CapturedAt     time.Time
	FileAvailable  bool
}

// ImageQuery outlines filters for images recovered, empty ImageIds list means any ImageID
type ImageQuery struct {
	ImageIDs      []string
	CameraID      string
	From          *time.Time
	To            *time.Time
	FileAvailable *bool
}

// CreateImage persists an image record and snapshots its camera configuration.
func (db *Database) CreateImage(
	ctx context.Context,
	imageID string,
	imageReference string,
	cameraID string,
	capturedAt time.Time,
) error {
	result, err := db.pool.Exec(ctx, `
		INSERT INTO images (
			image_id,
			image_reference,
			camera_id,
			camera_snapshot,
			captured_at
		)
		SELECT
			$1,
			$2,
			c.camera_id,
			to_jsonb(c),
			$4
		FROM cameras AS c
		WHERE c.camera_id = $3;
	`,
		imageID,
		imageReference,
		cameraID,
		capturedAt,
	)
	if err != nil {
		return fmt.Errorf("create image record: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("camera %q does not exist", cameraID)
	}

	return nil
}

// GetImage retrieves an image record by its ID.
func (db *Database) GetImage(ctx context.Context, imageID string) (Image, error) {
	var image Image

	err := db.pool.QueryRow(ctx, `
		SELECT
			image_id::text,
			image_reference,
			camera_id::text,
			camera_snapshot,
			captured_at,
			file_available
		FROM images
		WHERE image_id = $1;
	`, imageID).Scan(
		&image.ImageID,
		&image.ImageReference,
		&image.CameraID,
		&image.CameraSnapshot,
		&image.CapturedAt,
		&image.FileAvailable,
	)
	if err != nil {
		return Image{}, fmt.Errorf("get image %q: %w", imageID, err)
	}

	return image, nil
}

// ListImages by ImageQuery
func (db *Database) ListImages(ctx context.Context, query ImageQuery) ([]Image, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT
			image_id::text,
			image_reference,
			camera_id::text,
			camera_snapshot,
			captured_at,
			file_available
		FROM images
		WHERE
			(COALESCE(cardinality($1::text[]), 0) = 0
					OR image_id::text = ANY($1::text[]))
			AND ($2 = '' OR camera_id::text = $2)
			AND ($3::timestamptz IS NULL OR captured_at >= $3)
			AND ($4::timestamptz IS NULL OR captured_at < $4)
			AND ($5::boolean IS NULL OR file_available = $5)
		ORDER BY
			captured_at DESC,
			image_id;
	`,
		query.ImageIDs,
		query.CameraID,
		query.From,
		query.To,
		query.FileAvailable,
	)
	if err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}
	defer rows.Close()

	images := make([]Image, 0, len(query.ImageIDs))

	for rows.Next() {
		var image Image

		if err := rows.Scan(
			&image.ImageID,
			&image.ImageReference,
			&image.CameraID,
			&image.CameraSnapshot,
			&image.CapturedAt,
			&image.FileAvailable,
		); err != nil {
			return nil, fmt.Errorf("scan image: %w", err)
		}

		images = append(images, image)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate images: %w", err)
	}

	return images, nil
}

func (d *Database) MarkImageUnavailable(ctx context.Context, imageID string) error {
	_, err := d.pool.Exec(ctx, `
		UPDATE images
		SET file_available = FALSE
		WHERE image_id = $1
	`, imageID)
	if err != nil {
		return fmt.Errorf("mark image unavailable: %w", err)
	}

	return nil
}

// ListImagesEligibleForRetention retrieves available images captured before the cutoff.
func (d *Database) ListImagesEligibleForRetention(ctx context.Context, cutoff time.Time) ([]Image, error) {
	rows, err := d.pool.Query(ctx, `
		SELECT
			image_id::text,
			image_reference,
			camera_id::text,
			camera_snapshot,
			captured_at,
			file_available
		FROM images
		WHERE captured_at < $1
		  AND file_available = TRUE
		ORDER BY captured_at;
	`, cutoff)
	if err != nil {
		return nil, fmt.Errorf("query images eligible for retention: %w", err)
	}
	defer rows.Close()

	images := []Image{}

	for rows.Next() {
		var image Image

		if err := rows.Scan(
			&image.ImageID,
			&image.ImageReference,
			&image.CameraID,
			&image.CameraSnapshot,
			&image.CapturedAt,
			&image.FileAvailable,
		); err != nil {
			return nil, fmt.Errorf("scan image eligible for retention: %w", err)
		}

		images = append(images, image)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate images eligible for retention: %w", err)
	}

	return images, nil
}

// GetLatestAvailableImageByCameraID retrieves the most recently captured
// image for a camera whose file is available in object storage.
func (db *Database) GetLatestAvailableImageByCameraID(ctx context.Context, cameraID string) (Image, error) {
	var image Image

	err := db.pool.QueryRow(ctx, `
		SELECT
			image_id::text,
			image_reference,
			camera_id::text,
			camera_snapshot,
			captured_at,
			file_available
		FROM images
		WHERE camera_id = $1
			AND file_available = TRUE
		ORDER BY
			captured_at DESC,
			image_id DESC
		LIMIT 1
	`, cameraID).Scan(
		&image.ImageID,
		&image.ImageReference,
		&image.CameraID,
		&image.CameraSnapshot,
		&image.CapturedAt,
		&image.FileAvailable,
	)
	if err != nil {
		return Image{}, fmt.Errorf("get latest available image by camera ID: %w", err)
	}

	return image, nil
}
