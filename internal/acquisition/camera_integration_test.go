package acquisition

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluenviron/gortsplib/v5"
	"github.com/bluenviron/gortsplib/v5/pkg/base"
	"github.com/bluenviron/gortsplib/v5/pkg/description"
	"github.com/bluenviron/gortsplib/v5/pkg/format"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h265"
)

func TestCameraReconnectsAfterRTSPInterruption(t *testing.T) {
	forma, accessUnits := loadH265Fixture(t)

	firstServer, address := startTestRTSPServer(t, "", forma, accessUnits)

	var frameCount atomic.Int64
	statuses := make(chan string, 64)

	camera := Camera{
		URL:                 "rtsp://" + address + "/stream",
		AcquisitionInterval: 50 * time.Millisecond,
		OnFrame: func(_ *image.RGBA, _ time.Time) {
			frameCount.Add(1)
		},
		OnStatus: func(status string, _ error) {
			select {
			case statuses <- status:
			default:
			}
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	workerDone := make(chan struct{})

	go func() {
		defer close(workerDone)
		runCamera(ctx, camera, func(ctx context.Context, camera Camera) error {
			return camera.Connect(ctx)
		}, 100*time.Millisecond)
	}()

	defer func() {
		cancel()
		<-workerDone
	}()

	waitForCameraStatus(t, statuses, "connected")
	waitForFrameCount(t, &frameCount, 1)

	// Interrupt the RTSP server.
	firstServer.Close()
	waitForCameraStatus(t, statuses, "disconnected")

	framesBeforeReconnect := frameCount.Load()

	// Restore the server on the same address.
	secondServer, _ := startTestRTSPServer(t, address, forma, accessUnits)
	defer secondServer.Close()

	waitForCameraStatus(t, statuses, "connected")
	waitForFrameCount(t, &frameCount, framesBeforeReconnect+1)
}

func waitForCameraStatus(t *testing.T, statuses <-chan string, expected string) {
	t.Helper()

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()

	for {
		select {
		case status := <-statuses:
			if status == expected {
				return
			}
		case <-timer.C:
			t.Fatalf("timed out waiting for camera status %q", expected)
		}
	}
}

func waitForFrameCount(t *testing.T, count *atomic.Int64, expected int64) {
	t.Helper()

	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()

	for {
		if count.Load() >= expected {
			return
		}

		select {
		case <-ticker.C:
		case <-timer.C:
			t.Fatalf("timed out waiting for %d frames; received %d", expected, count.Load())
		}
	}
}

type testRTSPHandler struct {
	stream *gortsplib.ServerStream
	ready  chan struct{}
}

func (h *testRTSPHandler) OnDescribe(
	_ *gortsplib.ServerHandlerOnDescribeCtx,
) (*base.Response, *gortsplib.ServerStream, error) {
	<-h.ready

	return &base.Response{StatusCode: base.StatusOK}, h.stream, nil
}

func (h *testRTSPHandler) OnSetup(
	_ *gortsplib.ServerHandlerOnSetupCtx,
) (*base.Response, *gortsplib.ServerStream, error) {
	<-h.ready

	return &base.Response{StatusCode: base.StatusOK}, h.stream, nil
}

func (h *testRTSPHandler) OnPlay(
	_ *gortsplib.ServerHandlerOnPlayCtx,
) (*base.Response, error) {
	return &base.Response{StatusCode: base.StatusOK}, nil
}

type testRTSPServer struct {
	server        *gortsplib.Server
	stream        *gortsplib.ServerStream
	cancel        context.CancelFunc
	publisherDone chan struct{}
}

func startTestRTSPServer(
	t *testing.T,
	address string,
	forma *format.H265,
	accessUnits [][][]byte,
) (*testRTSPServer, string) {
	t.Helper()

	if address == "" {
		address = "127.0.0.1:0"
	}

	handler := &testRTSPHandler{
		ready: make(chan struct{}),
	}

	server := &gortsplib.Server{
		RTSPAddress: address,
		Handler:     handler,
	}

	streamFormat := &format.H265{PayloadTyp: forma.PayloadTyp}
	streamFormat.VPS = forma.VPS
	streamFormat.SPS = forma.SPS
	streamFormat.PPS = forma.PPS

	media := &description.Media{
		Type:    description.MediaTypeVideo,
		Formats: []format.Format{streamFormat},
	}

	stream := &gortsplib.ServerStream{
		Server: server,
		Desc: &description.Session{
			Medias: []*description.Media{media},
		},
	}

	handler.stream = stream

	if err := server.Start(); err != nil {
		t.Fatalf("start RTSP server: %v", err)
	}

	if err := stream.Initialize(); err != nil {
		server.Close()
		t.Fatalf("initialize RTSP stream: %v", err)
	}

	close(handler.ready)

	ctx, cancel := context.WithCancel(context.Background())
	publisherDone := make(chan struct{})

	go func() {
		defer close(publisherDone)
		publishH265(ctx, stream, media, streamFormat, accessUnits)
	}()

	return &testRTSPServer{
		server:        server,
		stream:        stream,
		cancel:        cancel,
		publisherDone: publisherDone,
	}, server.NetListener().Addr().String()
}

func (s *testRTSPServer) Close() {
	s.cancel()
	<-s.publisherDone
	s.server.Close()
	s.stream.Close()
}

func publishH265(
	ctx context.Context,
	stream *gortsplib.ServerStream,
	media *description.Media,
	forma *format.H265,
	accessUnits [][][]byte,
) {
	encoder, err := forma.CreateEncoder()
	if err != nil {
		return
	}

	encoder.PayloadType = forma.PayloadTyp
	encoder.PayloadMaxSize = 1200

	ssrc := uint32(1234)
	encoder.SSRC = &ssrc

	if err := encoder.Init(); err != nil {
		return
	}

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	var timestamp uint32

	for {
		for _, accessUnit := range accessUnits {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}

			packets, err := encoder.Encode(accessUnit)
			if err != nil {
				return
			}

			for _, packet := range packets {
				packet.Timestamp = timestamp
				if err := stream.WritePacketRTP(media, packet); err != nil {
					return
				}
			}

			timestamp += 9000
		}
	}
}

func loadH265Fixture(t *testing.T) (*format.H265, [][][]byte) {
	t.Helper()

	data, err := os.ReadFile("testdata/camera-stream.h265")
	if err != nil {
		t.Fatalf("read H.265 fixture: %v", err)
	}

	nalus := splitH265NALUs(data)

	var vps, sps, pps []byte
	var accessUnits [][][]byte
	var current [][]byte
	hasVCL := false

	flush := func() {
		if hasVCL {
			accessUnits = append(accessUnits, current)
		}
		current = nil
		hasVCL = false
	}

	for _, nalu := range nalus {
		if len(nalu) < 2 {
			continue
		}

		naluType := h265.NALUType((nalu[0] >> 1) & 0x3f)

		switch naluType {
		case h265.NALUType_VPS_NUT:
			vps = nalu
		case h265.NALUType_SPS_NUT:
			sps = nalu
		case h265.NALUType_PPS_NUT:
			pps = nalu
		case h265.NALUType_AUD_NUT:
			flush()
		default:
			if naluType <= 31 {
				current = append(current, nalu)
				hasVCL = true
			} else if hasVCL {
				current = append(current, nalu)
			}
		}
	}

	flush()

	if len(vps) == 0 || len(sps) == 0 || len(pps) == 0 {
		t.Fatal("H.265 fixture is missing VPS, SPS, or PPS")
	}

	if len(accessUnits) == 0 {
		t.Fatal("H.265 fixture contains no access units")
	}

	if !h265.IsRandomAccess(accessUnits[0]) {
		t.Fatal("first H.265 access unit is not a random-access frame")
	}

	forma := &format.H265{
		PayloadTyp: 96,
		VPS:        vps,
		SPS:        sps,
		PPS:        pps,
	}

	return forma, accessUnits
}

func splitH265NALUs(data []byte) [][]byte {
	var nalus [][]byte

	start, prefixLength := findH265StartCode(data, 0)

	for start >= 0 {
		naluStart := start + prefixLength
		nextStart, _ := findH265StartCode(data, naluStart)

		end := len(data)
		if nextStart >= 0 {
			end = nextStart
		}

		nalu := bytes.TrimRight(data[naluStart:end], "\x00")
		if len(nalu) > 0 {
			nalus = append(nalus, bytes.Clone(nalu))
		}

		start = nextStart
		if start >= 0 {
			_, prefixLength = findH265StartCode(data, start)
		}
	}

	return nalus
}

func findH265StartCode(data []byte, offset int) (int, int) {
	for i := offset; i+3 <= len(data); i++ {
		if i+4 <= len(data) &&
			data[i] == 0 && data[i+1] == 0 &&
			data[i+2] == 0 && data[i+3] == 1 {
			return i, 4
		}

		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
			return i, 3
		}
	}

	return -1, 0
}

var _ = fmt.Sprintf
