package server

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// cameraResponse represents a camera configuration returned by the API.
type cameraResponse struct {
	CameraID                   string  `json:"camera_id"`
	CameraName                 string  `json:"camera_name"`
	RTSPURL                    string  `json:"rtsp_url"`
	Location                   *string `json:"location"`
	Status                     string  `json:"status"`
	AcquisitionIntervalSeconds float64 `json:"acquisition_interval_seconds"`
}

type cameraStatusRequest struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// cameraStatusHandler handles camera status reports.
func (s *Server) cameraStatusHandler(w http.ResponseWriter, r *http.Request) {
	cameraID := r.PathValue("camera_id")

	var request cameraStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if request.Status != "connected" && request.Status != "disconnected" {
		http.Error(w, "invalid camera status", http.StatusBadRequest)
		return
	}

	fmt.Printf(
		"Camera status received: camera_id=%s status=%s error=%s\n",
		cameraID,
		request.Status,
		request.Error,
	)

	w.WriteHeader(http.StatusOK)
}

// listCamerasHandler returns all registered camera configurations.
func (s *Server) listCamerasHandler(w http.ResponseWriter, r *http.Request) {
	cameras, err := s.db.ListCameras(r.Context())
	if err != nil {
		http.Error(w, "failed to retrieve cameras", http.StatusInternalServerError)
		return
	}

	response := make([]cameraResponse, 0, len(cameras))

	for _, camera := range cameras {
		response = append(response, cameraResponse{
			CameraID:                   camera.CameraID,
			CameraName:                 camera.CameraName,
			RTSPURL:                    camera.RTSPURL,
			Location:                   camera.Location,
			Status:                     camera.Status,
			AcquisitionIntervalSeconds: camera.AcquisitionIntervalSeconds,
		})
	}

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(response); err != nil {
		return
	}
}
