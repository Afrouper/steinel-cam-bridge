package onvif

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/Afrouper/steinel-cam-bridge/pkg/events"
	"github.com/Afrouper/steinel-cam-bridge/pkg/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubFeatureDisabledUpstream struct{}

func (u *stubFeatureDisabledUpstream) ListRecordings(context.Context, time.Time, time.Time, int, int, string) (*storage.RecordingListResponse, error) {
	return &storage.RecordingListResponse{}, nil
}

func (u *stubFeatureDisabledUpstream) GetRecording(context.Context, string) (*storage.RecordingItem, error) {
	return nil, storage.ErrStorageNotFound
}

func (u *stubFeatureDisabledUpstream) StreamThumbnail(context.Context, string, io.Writer) error {
	return storage.ErrFeatureDisabled
}

func (u *stubFeatureDisabledUpstream) StreamVideo(context.Context, string, io.Writer, func(string, int64)) error {
	return storage.ErrFeatureDisabled
}

type stubFrameExtractor struct {
	jpeg []byte
}

func (e *stubFrameExtractor) IsAvailable() bool {
	return true
}

func (e *stubFrameExtractor) ExtractFrame(_ context.Context, _ string, _ time.Duration, dstPath string) error {
	return os.WriteFile(dstPath, e.jpeg, 0644)
}

func TestAPI_MultiCameraPathRoutingAndCacheFallback(t *testing.T) {
	cam1Bus := events.NewBus()
	cam2Bus := events.NewBus()

	cam1Cache := storage.NewRecordingCache(t.TempDir(), 5, &stubFrameExtractor{jpeg: []byte("cam1-thumb")})
	cam2Cache := storage.NewRecordingCache(t.TempDir(), 5, &stubFrameExtractor{jpeg: []byte("cam2-thumb")})

	cam1Provider := storage.NewCachedRecordingProvider(cam1Cache, func() storage.RecordingProvider {
		return &stubFeatureDisabledUpstream{}
	})
	cam2Provider := storage.NewCachedRecordingProvider(cam2Cache, func() storage.RecordingProvider {
		return &stubFeatureDisabledUpstream{}
	})

	now := time.Now().UTC()
	_, err := cam2Cache.Add(context.Background(), storage.RecordingItem{
		ID:        "1796020519",
		StartTime: now,
		EndTime:   now.Add(30 * time.Second),
	}, bytes.NewReader([]byte("cam2-mp4-data")))
	require.NoError(t, err)

	srv := NewServer(
		8000, 8554, "steinel-haustuer", "aac",
		"dev-1", "prod-1", "L 625 CAM SC", "00:0C:43:00:01:02",
		"", "",
		nil, nil, nil, nil,
		func() storage.RecordingProvider { return cam1Provider },
		cam1Bus,
	)
	srv.SetChannels([]CameraChannel{
		{
			Index:             1,
			Name:              "Haustuer",
			Path:              "steinel-haustuer",
			AudioCodec:        "aac",
			RecordingProvider: func() storage.RecordingProvider { return cam1Provider },
			EventBus:          cam1Bus,
		},
		{
			Index:             2,
			Name:              "Muelltonnen",
			Path:              "steinel-muelltonnen",
			AudioCodec:        "aac",
			RecordingProvider: func() storage.RecordingProvider { return cam2Provider },
			EventBus:          cam2Bus,
		},
	})

	handler := srv.HTTPHandler()

	// 1. Path-scoped thumbnail request for camera 2 succeeds (no 501 from camera 1)
	req := httptest.NewRequest(http.MethodGet, "/api/cameras/steinel-muelltonnen/sdcard/events/1796020519/thumbnail.jpg", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, []byte("cam2-thumb"), w.Body.Bytes())

	// 2. Path-scoped video request for camera 2 succeeds
	reqVid := httptest.NewRequest(http.MethodGet, "/api/cameras/steinel-muelltonnen/sdcard/events/1796020519/video.mp4", nil)
	wVid := httptest.NewRecorder()
	handler.ServeHTTP(wVid, reqVid)
	assert.Equal(t, http.StatusOK, wVid.Code)
	assert.Equal(t, []byte("cam2-mp4-data"), wVid.Body.Bytes())

	// 3. Path-scoped events list for camera 2 returns camera 2's recording
	reqList := httptest.NewRequest(http.MethodGet, "/api/cameras/steinel-muelltonnen/sdcard/events", nil)
	wList := httptest.NewRecorder()
	handler.ServeHTTP(wList, reqList)
	assert.Equal(t, http.StatusOK, wList.Code)
	var list []storage.RecordingItem
	require.NoError(t, json.Unmarshal(wList.Body.Bytes(), &list))
	require.Len(t, list, 1)
	assert.Equal(t, "1796020519", list[0].ID)

	// 4. Path-scoped single camera metadata & status
	reqCam := httptest.NewRequest(http.MethodGet, "/api/cameras/steinel-muelltonnen", nil)
	wCam := httptest.NewRecorder()
	handler.ServeHTTP(wCam, reqCam)
	assert.Equal(t, http.StatusOK, wCam.Code)

	reqStatus := httptest.NewRequest(http.MethodGet, "/api/cameras/steinel-muelltonnen/status", nil)
	wStatus := httptest.NewRecorder()
	handler.ServeHTTP(wStatus, reqStatus)
	assert.Equal(t, http.StatusOK, wStatus.Code)

	// 5. Unknown camera path returns 404
	reqUnknown := httptest.NewRequest(http.MethodGet, "/api/cameras/unknown/sdcard/events/1796020519/thumbnail.jpg", nil)
	wUnknown := httptest.NewRecorder()
	handler.ServeHTTP(wUnknown, reqUnknown)
	assert.Equal(t, http.StatusNotFound, wUnknown.Code)

	// 6. Legacy unscoped URL without ?camera= falls back to scanning cached channels
	reqLegacy := httptest.NewRequest(http.MethodGet, "/api/sdcard/events/1796020519/thumbnail.jpg", nil)
	wLegacy := httptest.NewRecorder()
	handler.ServeHTTP(wLegacy, reqLegacy)
	assert.Equal(t, http.StatusOK, wLegacy.Code)
	assert.Equal(t, []byte("cam2-thumb"), wLegacy.Body.Bytes())
}
