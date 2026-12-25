package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/database"
)

type imageResponse struct {
	ImageID        string          `json:"image_id"`
	ImageReference string          `json:"image_reference"`
	CameraID       string          `json:"camera_id"`
	CameraSnapshot json.RawMessage `json:"camera_snapshot"`
	CapturedAt     time.Time       `json:"captured_at"`
	FileAvailable  bool            `json:"file_available"`
}

func buildImageResponse(image database.Image) imageResponse {
	return imageResponse{
		ImageID:        image.ImageID,
		ImageReference: image.ImageReference,
		CameraID:       image.CameraID,
		CameraSnapshot: json.RawMessage(image.CameraSnapshot),
		CapturedAt:     image.CapturedAt,
		FileAvailable:  image.FileAvailable,
	}
}

type imagesResponse struct {
	Images []imageResponse `json:"images"`
}

func parseImageQuery(r *http.Request) (database.ImageQuery, error) {
	params := r.URL.Query()

	query := database.ImageQuery{
		CameraID: params.Get("camera_id"),
	}

	var errs []error

	for _, value := range params["image_ids"] {
		for id := range strings.SplitSeq(value, ",") {
			id = strings.TrimSpace(id)
			if id != "" {
				query.ImageIDs = append(query.ImageIDs, id)
			}
		}
	}

	if value := params.Get("from"); value != "" {
		from, err := time.Parse(time.RFC3339, value)
		if err != nil {
			errs = append(errs, errors.New("invalid from timestamp"))
		} else {
			query.From = &from
		}
	}

	if value := params.Get("to"); value != "" {
		to, err := time.Parse(time.RFC3339, value)
		if err != nil {
			errs = append(errs, errors.New("invalid to timestamp"))
		} else {
			query.To = &to
		}
	}

	if value := params.Get("file_available"); value != "" {
		available, err := strconv.ParseBool(value)
		if err != nil {
			errs = append(errs, errors.New("invalid file_available value"))
		} else {
			query.FileAvailable = &available
		}
	}

	return query, errors.Join(errs...)
}

func (s *Server) getImagesHandler(w http.ResponseWriter, r *http.Request) {
	query, err := parseImageQuery(r)
	if err != nil {
		http.Error(w, "malformed URL query", http.StatusBadRequest)
		return
	}

	images, err := s.db.ListImages(r.Context(), query)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	imageResponses := make([]imageResponse, 0, len(images))

	for _, image := range images {
		imageResponses = append(imageResponses, buildImageResponse(image))
	}

	response := imagesResponse{Images: imageResponses}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
		return
	}
}
