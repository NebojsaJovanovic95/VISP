package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/database"
)

type imageReference struct {
	ImageID        string `json:"image_id"`
	ImageReference string `json:"image_reference"`
}

type detectionsResponse struct {
	Detections []database.DetectionRecord `json:"detections"`
	Images     []imageReference           `json:"images"`
}

func parseDetectionQuery(r *http.Request) (database.DetectionQuery, error) {
	params := r.URL.Query()

	query := database.DetectionQuery{
		CameraID:       params.Get("camera_id"),
		ClassName:      params.Get("class_name"),
		ModelID:        params.Get("model_id"),
		SubscriptionID: params.Get("subscription_id"),
	}

	var errs []error

	if v := params.Get("from"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			errs = append(errs, fmt.Errorf("invalid from: %w", err))
		} else {
			query.From = &t
		}
	}

	if v := params.Get("to"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			errs = append(errs, fmt.Errorf("invalid to: %w", err))
		} else {
			query.To = &t
		}
	}

	if v := params.Get("class_id"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("invalid class_id: %w", err))
		} else {
			query.ClassID = &n
		}
	}

	if v := params.Get("min_confidence"); v != "" {
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("invalid min_confidence: %w", err))
		} else {
			query.MinConfidence = &n
		}
	}

	return query, errors.Join(errs...)
}

func buildDetectionsResponse(records []database.DetectionRecord) detectionsResponse {
	images := make([]imageReference, 0)
	seen := make(map[string]struct{})

	for _, record := range records {
		if _, exists := seen[record.ImageID]; exists {
			continue
		}

		seen[record.ImageID] = struct{}{}

		images = append(images, imageReference{
			ImageID:        record.ImageID,
			ImageReference: record.ImageReference,
		})
	}

	return detectionsResponse{
		Detections: records,
		Images:     images,
	}
}

func (s *Server) getDetectionsHandler(w http.ResponseWriter, r *http.Request) {
	query, err := parseDetectionQuery(r)
	if err != nil {
		http.Error(w, "malformed URL query", http.StatusBadRequest)
		return
	}

	detectionRecords, err := s.db.ListDetections(r.Context(), query)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	response := buildDetectionsResponse(detectionRecords)

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
		return
	}
}
