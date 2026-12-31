# Camera Acquisition Testing

go test ./internal/acquisition/...
go test ./internal/acquisition/... -count=1
go test -race ./internal/acquisition/... -count=1

## Live Test

make run-server
make run-acquisition
make sure you see frames being submitted
pull the ethernet plut from camera
wait and confirm connection failure
plug it back in
wait and confirm camera recovery and resuming of frame submissions to server
