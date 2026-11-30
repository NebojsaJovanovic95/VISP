package messaging

import (
	"encoding/json"
	"testing"
	"time"
)

func TestInferenceResultJSON(t *testing.T) {
	result := InferenceResult{
		TaskID:             "task-123",
		Status:             "completed",
		CompletedAt:        time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC),
		ProcessingDuration: 420 * time.Millisecond,
		Detections: []Detection{
			{
				ClassID:    0,
				ClassName:  "person",
				Confidence: 0.96,
				XMin:       0.12,
				YMin:       0.18,
				Width:      0.35,
				Height:     0.82,
			},
		},
	}

	data, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal inference result: %v", err)
	}

	var got map[string]json.RawMessage
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal inference result: %v", err)
	}

	if string(got["task_id"]) != `"task-123"` {
		t.Errorf("unexpected task_id: %s", got["task_id"])
	}

	if string(got["status"]) != `"completed"` {
		t.Errorf("unexpected status: %s", got["status"])
	}

	if string(got["completed_at"]) != `"2026-11-30T20:00:00Z"` {
		t.Errorf("unexpected completed_at: %s", got["completed_at"])
	}

	if string(got["processing_duration"]) != "420000000" {
		t.Errorf("unexpected processing_duration: got %s, want 420000000", got["processing_duration"])
	}

	var detections []Detection
	if err := json.Unmarshal(got["detections"], &detections); err != nil {
		t.Fatalf("unmarshal detections: %v", err)
	}

	if len(detections) != 1 {
		t.Fatalf("expected 1 detection, got %d", len(detections))
	}

	if detections[0].ClassName != "person" {
		t.Errorf("unexpected detection class_name: %s", detections[0].ClassName)
	}
}
