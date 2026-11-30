package messaging

import "time"

type InferenceResult struct {
	TaskID             string        `json:"task_id"`
	Status             string        `json:"status"`
	CompletedAt        time.Time     `json:"completed_at"`
	ProcessingDuration time.Duration `json:"processing_duration"`
	Detections         []Detection   `json:"detections"`
}

type Detection struct {
	ClassID    int     `json:"class_id"`
	ClassName  string  `json:"class_name"`
	Confidence float64 `json:"confidence"`
	XMin       float64 `json:"x_min"`
	YMin       float64 `json:"y_min"`
	Width      float64 `json:"width"`
	Height     float64 `json:"height"`
}
