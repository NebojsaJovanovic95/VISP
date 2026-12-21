package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/NebojsaJovanovic95/VISP/internal/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const maxFrameSize = 50 << 20 // 50 MiB

// frameMetadata describes the metadata accompanying an acquired frame.
type frameMetadata struct {
	CameraID   string    `json:"camera_id"`
	CapturedAt time.Time `json:"captured_at"`
}

type parsedFrameRequest struct {
	Metadata    frameMetadata
	ImageFile   multipart.File
	ImageHeader *multipart.FileHeader
}

type frameRequestError struct {
	Status  int
	Message string
}

func (e *frameRequestError) Error() string {
	return e.Message
}

func parseFrameRequest(
	w http.ResponseWriter,
	r *http.Request,
) (*parsedFrameRequest, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFrameSize)

	if err := r.ParseMultipartForm(1 << 20); err != nil {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}

		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return nil, &frameRequestError{
				Status:  http.StatusRequestEntityTooLarge,
				Message: "frame exceeds maximum allowed size",
			}
		}

		return nil, &frameRequestError{
			Status:  http.StatusBadRequest,
			Message: "invalid multipart request",
		}
	}

	cleanup := func() {
		_ = r.MultipartForm.RemoveAll()
	}

	var metadata frameMetadata

	if err := json.Unmarshal([]byte(r.FormValue("metadata")), &metadata); err != nil {
		cleanup()
		return nil, &frameRequestError{
			Status:  http.StatusBadRequest,
			Message: "invalid frame metadata",
		}
	}

	if strings.TrimSpace(metadata.CameraID) == "" || metadata.CapturedAt.IsZero() {
		cleanup()
		return nil, &frameRequestError{
			Status:  http.StatusBadRequest,
			Message: "camera_id and captured_at are required",
		}
	}

	imageFile, imageHeader, err := r.FormFile("image")
	if err != nil {
		cleanup()
		return nil, &frameRequestError{
			Status:  http.StatusBadRequest,
			Message: "image file is required",
		}
	}

	fail := func(status int, message string) (*parsedFrameRequest, error) {
		_ = imageFile.Close()
		cleanup()

		return nil, &frameRequestError{
			Status:  status,
			Message: message,
		}
	}

	header := make([]byte, 512)
	n, err := imageFile.Read(header)
	if err != nil && !errors.Is(err, io.EOF) {
		return fail(http.StatusBadRequest, "failed to read image")
	}

	if http.DetectContentType(header[:n]) != "image/png" {
		return fail(http.StatusBadRequest, "image must be a PNG")
	}

	if _, err := imageFile.Seek(0, io.SeekStart); err != nil {
		return fail(http.StatusInternalServerError, "failed to read image")
	}

	return &parsedFrameRequest{
		Metadata:    metadata,
		ImageFile:   imageFile,
		ImageHeader: imageHeader,
	}, nil
}

// receiveFrameHandler receives an acquired image and its capture metadata.
func (s *Server) receiveFrameHandler(w http.ResponseWriter, r *http.Request) {
	frame, err := parseFrameRequest(w, r)
	if err != nil {
		requestErr, ok := errors.AsType[*frameRequestError](err)
		if !ok {
			http.Error(w, "invalid frame request", http.StatusBadRequest)
			return
		}

		http.Error(w, requestErr.Message, requestErr.Status)
		return
	}

	defer frame.ImageFile.Close()
	defer r.MultipartForm.RemoveAll()

	imageID := uuid.NewString()
	objectKey := "frames/" + imageID + ".png"

	imageReference, err := s.storage.Upload(
		r.Context(),
		objectKey,
		frame.ImageFile,
		frame.ImageHeader.Size,
		"image/png",
	)
	if err != nil {
		log.Printf("Failed to upload frame %s: %v", imageID, err)
		http.Error(w, "failed to save image", http.StatusInternalServerError)
		return
	}

	if err := s.db.CreateImage(
		r.Context(),
		imageID,
		imageReference,
		frame.Metadata.CameraID,
		frame.Metadata.CapturedAt,
	); err != nil {
		log.Printf("Failed to create image record %s: %v", imageID, err)
		http.Error(w, "failed to save image metadata", http.StatusInternalServerError)
		return
	}

	log.Printf(
		"Received frame: camera_id=%s captured_at=%s image_id=%s image_reference=%s",
		frame.Metadata.CameraID,
		frame.Metadata.CapturedAt.Format(time.RFC3339Nano),
		imageID,
		imageReference,
	)

	tasks, schedulingErr := s.scheduleInferenceForCamera(
		r.Context(),
		frame.Metadata.CameraID,
	)
	if schedulingErr != nil {
		log.Printf(
			"Inference scheduling encountered errors for camera %s after receiving image %s: %v",
			frame.Metadata.CameraID,
			imageID,
			schedulingErr,
		)
	}

	if len(tasks) > 0 {
		log.Printf(
			"Created %d inference task(s) for camera %s after receiving image %s",
			len(tasks),
			frame.Metadata.CameraID,
			imageID,
		)

		if err := s.dispatchInferenceTasks(r.Context(), tasks); err != nil {
			log.Printf(
				"Inference dispatch encountered errors for camera %s after receiving image %s: %v",
				frame.Metadata.CameraID,
				imageID,
				err,
			)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	if err := json.NewEncoder(w).Encode(map[string]string{
		"image_id": imageID,
	}); err != nil {
		log.Printf("Encode frame response: %v", fmt.Errorf("%w", err))
	}
}

// getImageHandler retrieves a stored image by its ID.
func (s *Server) getImageHandler(w http.ResponseWriter, r *http.Request) {
	imageID := r.PathValue("image_id")

	if _, err := uuid.Parse(imageID); err != nil {
		http.Error(w, "invalid image ID", http.StatusBadRequest)
		return
	}

	image, err := s.db.GetImage(r.Context(), imageID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "image not found", http.StatusNotFound)
			return
		}

		log.Printf("Failed to retrieve image metadata %s: %v", imageID, err)
		http.Error(w, "failed to retrieve image", http.StatusInternalServerError)
		return
	}

	if !image.FileAvailable {
		http.Error(w, "image file is no longer available", http.StatusGone)
		return
	}

	body, err := s.storage.Download(r.Context(), image.ImageReference)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotFound) {
			if markErr := s.db.MarkImageUnavailable(r.Context(), imageID); markErr != nil {
				log.Printf("Failed to mark image %s unavailable: %v", imageID, markErr)
			}

			http.Error(w, "image file is no longer available", http.StatusGone)
			return
		}

		log.Printf("Failed to download image %s: %v", imageID, err)
		http.Error(w, "failed to retrieve image", http.StatusInternalServerError)
		return
	}
	defer body.Close()

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	written, err := io.Copy(w, body)
	if err != nil {
		log.Printf(
			"Failed to stream image %s after writing %d bytes: %v",
			imageID,
			written,
			err,
		)

		if written == 0 {
			http.Error(w, "failed to retrieve image", http.StatusInternalServerError)
		}
		return
	}
}
