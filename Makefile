.PHONY: build build-deployment run-server run-acquisition run-s3

# Development
build:
	mkdir -p bin
	go build -o bin/visp-server ./cmd/visp-server
	go build -o bin/camera-acquisition ./cmd/camera-acquisition

run-server:
	go build -o bin/visp-server ./cmd/visp-server
	@set -a; . ./.env; set +a; ./bin/visp-server

run-acquisition:
	go build -o bin/camera-acquisition ./cmd/camera-acquisition
	./bin/camera-acquisition

run-s3:
	@set -a; . ./.env; set +a; \
	AWS_ACCESS_KEY_ID="$$S3_ACCESS_KEY" \
	AWS_SECRET_ACCESS_KEY="$$S3_SECRET_KEY" \
	S3_BUCKET="$$S3_BUCKET" \
	~/.local/bin/weed mini -dir="$$HOME/.local/share/seaweedfs"

build-deployment:
	mkdir -p bin/deployment
	podman run --rm \
		--userns=keep-id \
		-v "$(CURDIR):/src" \
		-w /src \
		golang:1.25.5-alpine3.25 \
		sh -c '\
			apk add --no-cache build-base pkgconf ffmpeg-dev && \
			CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/deployment/visp-server ./cmd/visp-server && \
			CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/deployment/camera-acquisition ./cmd/camera-acquisition \
		'
