package messaging

import (
	"encoding/json"
	"testing"
)

func TestInferenceJobJSON(t *testing.T) {
	job := InferenceJob{
		TaskID:         "task-123",
		ModelID:        "model-456",
		ImageReference: "frames/image-789.png",
	}

	data, err := json.Marshal(job)
	if err != nil {
		t.Fatalf("marshal inference job: %v", err)
	}

	var got map[string]string
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal inference job: %v", err)
	}

	expected := map[string]string{
		"task_id":         "task-123",
		"model_id":        "model-456",
		"image_reference": "frames/image-789.png",
	}

	if len(got) != len(expected) {
		t.Fatalf("expected %d fields, got %d: %v", len(expected), len(got), got)
	}

	for key, want := range expected {
		if got[key] != want {
			t.Errorf("expected %s to be %q, got %q", key, want, got[key])
		}
	}
}
