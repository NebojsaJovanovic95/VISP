-- +goose Up
ALTER TABLE inference_tasks
RENAME COLUMN submitted_at TO created_at;

ALTER TABLE inference_tasks
ADD COLUMN submitted_at TIMESTAMPTZ;

ALTER INDEX idx_tasks_status_submitted_at
RENAME TO idx_tasks_status_created_at;

CREATE INDEX idx_tasks_camera_subscription_created_at
ON inference_tasks (camera_subscription_id, created_at DESC)
WHERE submitted_at IS NOT NULL;

-- +goose Down
DROP INDEX idx_tasks_camera_subscription_created_at;

ALTER INDEX idx_tasks_status_created_at
RENAME TO idx_tasks_status_submitted_at;

ALTER TABLE inference_tasks
DROP COLUMN submitted_at;

ALTER TABLE inference_tasks
RENAME COLUMN created_at TO submitted_at;
