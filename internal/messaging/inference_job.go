package messaging

type InferenceJob struct {
	TaskID         string `json:"task_id"`
	ModelID        string `json:"model_id"`
	ImageReference string `json:"image_reference"`
}
