.PHONY: build test coverage fmt vet load-env run-server run-acquisition \
	run-s3 run-rabbitmq stop-rabbitmq \
	check-rabbitmq check-storage check-dependencies \
	migrate-up migrate-down \
	test-storage-integration \
	run-engine


load-env:
	@set -a; . ./.env; set +a; \

build:
	mkdir -p bin
	go build -o bin/visp-server ./cmd/visp-server
	go build -o bin/camera-acquisition ./cmd/camera-acquisition

run-s3:
	@set -a; . ./.env; set +a; \
	AWS_ACCESS_KEY_ID="$$S3_ACCESS_KEY" \
	AWS_SECRET_ACCESS_KEY="$$S3_SECRET_KEY" \
	S3_BUCKET="$$S3_BUCKET" \
	~/.local/bin/weed mini -dir="$$HOME/.local/share/seaweedfs"

run-rabbitmq:
	sudo systemctl start rabbitmq.service
	sudo rabbitmq-diagnostics -q ping

stop-rabbitmq:
	sudo systemctl stop rabbitmq.service

check-rabbitmq:
	@systemctl is-active --quiet rabbitmq.service || { echo "RabbitMQ is not running"; exit 1; }
	@sudo rabbitmq-diagnostics -q ping

SEAWEEDFS_FILER_URL ?= http://localhost:8888

check-storage:
	@curl --fail --silent --show-error "$(SEAWEEDFS_FILER_URL)/readyz" > /dev/null \
		|| { echo "SeaweedFS is not ready"; exit 1; }

check-postgres:
	@pg_isready -h localhost -p 5432 || { echo "PostgreSQL is not ready"; exit 1; }

check-dependencies: check-postgres check-rabbitmq check-storage

run-server:
	go build -o bin/visp-server ./cmd/visp-server
	@set -a; . ./.env; set +a; ./bin/visp-server

run-acquisition:
	go build -o bin/camera-acquisition ./cmd/camera-acquisition
	./bin/camera-acquisition

run-engine:
	@set -a; . ./.env; set +a; \
	cd inference-engine && \
	VISP_RABBITMQ_URL="$$VISP_RABBITMQ_URL" \
	S3_ENDPOINT="$$S3_ENDPOINT" \
	S3_REGION="$$S3_REGION" \
	S3_BUCKET="$$S3_BUCKET" \
	S3_ACCESS_KEY="$$S3_ACCESS_KEY" \
	S3_SECRET_KEY="$$S3_SECRET_KEY" \
	TEST_MODEL_ID="$$TEST_MODEL_ID"
	MODEL_REFERENCE="$$MODEL_REFERENCE" \
	.venv/bin/python -m inference_engine.main

test-storage-integration:
	@set -a; . ./.env; set +a; VISP_S3_INTEGRATION_TEST=1 go test ./internal/storage -run TestS3Integration -v

migrate-up:
	@set -a; . ./.env; set +a; goose -dir migrations postgres "postgres://$${POSTGRES_USER}:$${POSTGRES_PASSWORD}@$${POSTGRES_HOST}:$${POSTGRES_PORT}/$${POSTGRES_DB}?sslmode=$${POSTGRES_SSLMODE}" up

migrate-down:
	@set -a; . ./.env; set +a; goose -dir migrations postgres "postgres://$${POSTGRES_USER}:$${POSTGRES_PASSWORD}@$${POSTGRES_HOST}:$${POSTGRES_PORT}/$${POSTGRES_DB}?sslmode=$${POSTGRES_SSLMODE}" down
test:
	go test ./...

coverage:
	go test -cover ./...

fmt:
	gofmt -w .

vet:
	go vet ./...
