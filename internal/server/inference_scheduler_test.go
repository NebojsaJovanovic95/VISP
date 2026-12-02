package server

import (
	"testing"
	"time"
)

func TestIsInferenceDue(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	lastTaskCreatedAt := now.Add(-30 * time.Second)
	beforeDue := now.Add(-11 * time.Second)
	atDue := now.Add(-30 * time.Second)
	afterDue := now.Add(-45 * time.Second)
	futureTask := now.Add(time.Minute)

	tests := []struct {
		name              string
		scheduleJSON      []byte
		lastTaskCreatedAt *time.Time
		now               time.Time
		wantDue           bool
		wantErr           bool
	}{
		{
			name:              "no previous task",
			scheduleJSON:      []byte(`{"type":"interval","interval":"30s"}`),
			lastTaskCreatedAt: nil,
			now:               now,
			wantDue:           true,
		},
		{
			name:              "not yet due",
			scheduleJSON:      []byte(`{"type":"interval","interval":"30s"}`),
			lastTaskCreatedAt: &beforeDue,
			now:               now,
			wantDue:           false,
		},
		{
			name:              "exactly due",
			scheduleJSON:      []byte(`{"type":"interval","interval":"30s"}`),
			lastTaskCreatedAt: &atDue,
			now:               now,
			wantDue:           true,
		},
		{
			name:              "past due",
			scheduleJSON:      []byte(`{"type":"interval","interval":"30s"}`),
			lastTaskCreatedAt: &afterDue,
			now:               now,
			wantDue:           true,
		},
		{
			name:              "latest task is in the future",
			scheduleJSON:      []byte(`{"type":"interval","interval":"30s"}`),
			lastTaskCreatedAt: &futureTask,
			now:               now,
			wantDue:           false,
		},
		{
			name:         "invalid JSON",
			scheduleJSON: []byte(`{"type":`),
			now:          now,
			wantErr:      true,
		},
		{
			name:         "unsupported schedule type",
			scheduleJSON: []byte(`{"type":"cron","interval":"30s"}`),
			now:          now,
			wantErr:      true,
		},
		{
			name:         "invalid interval",
			scheduleJSON: []byte(`{"type":"interval","interval":"invalid"}`),
			now:          now,
			wantErr:      true,
		},
		{
			name:         "zero interval",
			scheduleJSON: []byte(`{"type":"interval","interval":"0s"}`),
			now:          now,
			wantErr:      true,
		},
		{
			name:         "negative interval",
			scheduleJSON: []byte(`{"type":"interval","interval":"-30s"}`),
			now:          now,
			wantErr:      true,
		},
	}

	_ = lastTaskCreatedAt // The individual cases provide their own timestamps.

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotDue, err := isInferenceDue(
				tt.scheduleJSON,
				tt.lastTaskCreatedAt,
				tt.now,
			)

			if (err != nil) != tt.wantErr {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}

			if err != nil {
				return
			}

			if gotDue != tt.wantDue {
				t.Errorf("expected due %v, got %v", tt.wantDue, gotDue)
			}
		})
	}
}

func TestIsImageWithinMaxAge(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	oneMinute := time.Minute
	tenSeconds := 10 * time.Second
	maxAgeZero := time.Duration(0)

	tests := []struct {
		name        string
		capturedAt  time.Time
		maxImageAge *time.Duration
		now         time.Time
		want        bool
	}{
		{
			name:        "no maximum age restriction",
			capturedAt:  now.Add(-24 * time.Hour),
			maxImageAge: nil,
			now:         now,
			want:        true,
		},
		{
			name:        "image within maximum age",
			capturedAt:  now.Add(-10 * time.Second),
			maxImageAge: &oneMinute,
			now:         now,
			want:        true,
		},
		{
			name:        "image exactly at maximum age",
			capturedAt:  now.Add(-time.Minute),
			maxImageAge: &oneMinute,
			now:         now,
			want:        true,
		},
		{
			name:        "image older than maximum age",
			capturedAt:  now.Add(-time.Minute - time.Second),
			maxImageAge: &oneMinute,
			now:         now,
			want:        false,
		},
		{
			name:        "image captured at current time with zero maximum age",
			capturedAt:  now,
			maxImageAge: &maxAgeZero,
			now:         now,
			want:        true,
		},
		{
			name:        "image older than zero maximum age",
			capturedAt:  now.Add(-tenSeconds),
			maxImageAge: &maxAgeZero,
			now:         now,
			want:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isImageWithinMaxAge(
				tt.capturedAt,
				tt.maxImageAge,
				tt.now,
			)

			if got != tt.want {
				t.Errorf("expected %v, got %v", tt.want, got)
			}
		})
	}
}
