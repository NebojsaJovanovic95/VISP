package database

import (
	// "context"
	// "fmt"
	"time"
)

type CameraSubscriptionDetails struct {
	CameraSubscriptionID string

	CameraID   string
	CameraName string

	SubscriptionID    string
	SubscriptionName  string
	InferenceSchedule []byte
	SavingPolicy      []byte
	MaxImageAge       *time.Duration

	ModelID        string
	ModelName      string
	ModelReference string
	ModelType      string
	ModelVersion   string

	LastTaskCreatedAt *time.Time
}
