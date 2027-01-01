package server

import (
	"context"
	"fmt"
	"log"
	"time"
)

// RunImageRetention identifies expired images and removes their stored files.
func (s *Server) RunImageRetention(ctx context.Context) error {
	cutoff := time.Now().UTC().Add(-s.imageRetentionPeriod)

	images, err := s.db.ListImagesEligibleForRetention(ctx, cutoff)
	if err != nil {
		return fmt.Errorf("list images eligible for retention: %w", err)
	}

	for _, image := range images {
		log.Printf("Deleting Image: %s\n", image.ImageID)
		if err := s.storage.Delete(ctx, image.ImageReference); err != nil {
			log.Printf(
				"failed to delete expired image %q: %v",
				image.ImageID,
				err,
			)
			continue
		}
		log.Printf("Deleted Image in Seaweed: %s\n", image.ImageReference)

		if err := s.db.MarkImageUnavailable(ctx, image.ImageID); err != nil {
			log.Printf(
				"deleted image file %q but failed to update database: %v",
				image.ImageID,
				err,
			)
		}

		log.Printf("Updated database: %s\n", image.ImageID)
	}

	return nil
}

// RunImageRetentionScheduler periodically removes expired image files.
func (s *Server) RunImageRetentionScheduler(ctx context.Context) {
	log.Printf("Image retention process started...")
	ticker := time.NewTicker(s.imageRetentionCheckInterval)
	defer ticker.Stop()

	// Run once at startup.
	if err := s.RunImageRetention(ctx); err != nil {
		log.Printf("image retention failed: %v", err)
	}

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			if err := s.RunImageRetention(ctx); err != nil {
				log.Printf("image retention failed: %v", err)
			}
		}
	}
}
