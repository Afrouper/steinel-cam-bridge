package onvif

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Afrouper/steinel-cam-bridge/pkg/logger"
	"github.com/Afrouper/steinel-cam-bridge/pkg/storage"
)

// withBasicAuth provides HTTP Basic and Digest Authentication protection for the REST API endpoints.
func (s *Server) withBasicAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.authUser != "" {
			if user, pass, ok := r.BasicAuth(); ok {
				if subtle.ConstantTimeCompare([]byte(user), []byte(s.authUser)) == 1 &&
					subtle.ConstantTimeCompare([]byte(pass), []byte(s.authPass)) == 1 {
					next(w, r)
					return
				}
			}

			authHeader := r.Header.Get("Authorization")
			isStale := false
			if s.nonceManager != nil && strings.HasPrefix(strings.ToLower(strings.TrimSpace(authHeader)), "digest ") {
				status, _ := ValidateDigestAuthWithReason(r.Method, r.URL.RequestURI(), r.Host, authHeader, s.authUser, s.authPass, ONVIFAuthRealm, s.nonceManager)
				if status == AuthStatusSuccess {
					next(w, r)
					return
				}
				if status == AuthStatusStale {
					isStale = true
				}
			}

			w.Header().Add("WWW-Authenticate", `Basic realm="Steinel CAM Bridge"`)
			if s.nonceManager != nil {
				staleAttr := ""
				if isStale {
					staleAttr = `, stale=true`
				}
				w.Header().Add("WWW-Authenticate", fmt.Sprintf(`Digest realm="%s", nonce="%s", qop="auth", algorithm=MD5%s`, ONVIFAuthRealm, s.nonceManager.Generate(), staleAttr))
			}
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// handleAPICameras returns the list of configured camera channels.
func (s *Server) handleAPICameras(w http.ResponseWriter, r *http.Request) {
	channels := s.Channels()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(channels)
}

// handleAPICameraSubroute routes path-scoped camera API requests under /api/cameras/<camera>/...
// to the corresponding endpoint handlers while preserving backward compatibility with ?camera=<path>.
func (s *Server) handleAPICameraSubroute(w http.ResponseWriter, r *http.Request) {
	subPath := strings.TrimPrefix(r.URL.Path, "/api/cameras/")
	if subPath == "" {
		s.handleAPICameras(w, r)
		return
	}

	cam, rest, hasRest := strings.Cut(subPath, "/")
	ch, ok := s.findChannel(cam)
	if !ok {
		http.Error(w, `{"error":"unknown camera"}`, http.StatusNotFound)
		return
	}

	if !hasRest || rest == "" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ch)
		return
	}

	r2 := r.Clone(r.Context())
	r2.URL.Path = "/api/" + rest
	q := r2.URL.Query()
	camKey := ch.Path
	if camKey == "" {
		camKey = cam
	}
	q.Set("camera", camKey)
	r2.URL.RawQuery = q.Encode()

	switch {
	case rest == "status":
		s.handleAPIStatus(w, r2)
	case rest == "light":
		s.handleAPILight(w, r2)
	case rest == "debug/command":
		s.handleAPIDebugCommand(w, r2)
	case rest == "sdcard/events":
		s.handleAPISDCardEvents(w, r2)
	case strings.HasPrefix(rest, "sdcard/events/"):
		s.handleAPISDCardItem(w, r2)
	default:
		http.NotFound(w, r)
	}
}

// handleAPIStatus returns the current camera and bridge telemetry as JSON.
func (s *Server) handleAPIStatus(w http.ResponseWriter, r *http.Request) {
	cam := r.URL.Query().Get("camera")
	bus := s.eventBus
	if cam != "" {
		if ch, ok := s.findChannel(cam); ok && ch.EventBus != nil {
			bus = ch.EventBus
		}
	}
	st := bus.GetStatus()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(st)
}

// handleAPILight controls the camera light mode (on, off, auto).
func (s *Server) handleAPILight(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("mode")
	if mode == "" {
		mode = "auto"
	}

	cam := r.URL.Query().Get("camera")
	var setLamp func(mode string) error
	if cam != "" {
		if ch, ok := s.findChannel(cam); ok && ch.SetLampFunc != nil {
			setLamp = ch.SetLampFunc
		}
	}
	if setLamp == nil && s.deviceIO != nil {
		setLamp = s.deviceIO.setLampFunc
	}

	if setLamp != nil {
		if err := setLamp(mode); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// handleAPISDCardEvents lists MicroSD card recording events with optional time range and pagination.
func (s *Server) handleAPISDCardEvents(w http.ResponseWriter, r *http.Request) {
	cam := r.URL.Query().Get("camera")
	providerFunc := s.recordingProvider
	if cam != "" {
		if ch, ok := s.findChannel(cam); ok && ch.RecordingProvider != nil {
			providerFunc = ch.RecordingProvider
		}
	}

	if providerFunc == nil {
		http.Error(w, `{"error":"sdcard recording feature not configured"}`, http.StatusNotImplemented)
		return
	}
	provider := providerFunc()
	if provider == nil {
		http.Error(w, `{"error":"camera offline"}`, http.StatusServiceUnavailable)
		return
	}

	q := r.URL.Query()
	var startTime, endTime time.Time
	if startStr := q.Get("start"); startStr != "" {
		if ts, err := strconv.ParseInt(startStr, 10, 64); err == nil {
			startTime = time.Unix(ts, 0).UTC()
		} else if t, err := time.Parse(time.RFC3339, startStr); err == nil {
			startTime = t.UTC()
		}
	}
	if endStr := q.Get("end"); endStr != "" {
		if ts, err := strconv.ParseInt(endStr, 10, 64); err == nil {
			endTime = time.Unix(ts, 0).UTC()
		} else if t, err := time.Parse(time.RFC3339, endStr); err == nil {
			endTime = t.UTC()
		}
	}

	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	eventType := q.Get("type")

	resp, err := provider.ListRecordings(r.Context(), startTime, endTime, page, limit, eventType)
	if err != nil {
		if errors.Is(err, storage.ErrStorageBusy) {
			http.Error(w, `{"error":"sdcard busy"}`, http.StatusTooManyRequests)
			return
		}
		http.Error(w, fmt.Sprintf(`{"error":%q}`, err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if resp == nil || len(resp.List) == 0 {
		_, _ = w.Write([]byte(`[]`))
		return
	}
	_ = json.NewEncoder(w).Encode(resp.List)
}

func (s *Server) resolveLiveSnapshotFunc(cam string) func(ctx context.Context) ([]byte, error) {
	if cam != "" {
		if ch, ok := s.findChannel(cam); ok && ch.LiveSnapshotFunc != nil {
			return ch.LiveSnapshotFunc
		}
	}
	s.channelsMu.RLock()
	fn := s.liveSnapshotFunc
	if fn == nil && len(s.channels) > 0 {
		fn = s.channels[0].LiveSnapshotFunc
	}
	s.channelsMu.RUnlock()
	return fn
}

// handleAPISDCardItem handles single recording metadata queries or video/thumbnail streaming.
func (s *Server) handleAPISDCardItem(w http.ResponseWriter, r *http.Request) {
	cam := r.URL.Query().Get("camera")
	providerFunc := s.recordingProvider
	if cam != "" {
		if ch, ok := s.findChannel(cam); ok && ch.RecordingProvider != nil {
			providerFunc = ch.RecordingProvider
		}
	}

	subPath := strings.TrimPrefix(r.URL.Path, "/api/sdcard/events/")
	parts := strings.Split(strings.Trim(subPath, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.Error(w, "Invalid path format. Expected /api/sdcard/events/<id> or /api/sdcard/events/<id>/<action>", http.StatusBadRequest)
		return
	}

	rawID := parts[0]
	if strings.Contains(rawID, "/") || strings.Contains(rawID, "\\") || strings.Contains(rawID, "..") {
		http.Error(w, "Invalid recording ID", http.StatusBadRequest)
		return
	}
	id := rawID

	// Serve live stream snapshots for "latest" even when no recording provider is ready yet.
	if len(parts) > 1 && id == "latest" {
		switch parts[1] {
		case "snapshot.jpg", "thumbnail.jpg", "snapshot":
			if liveSnapFn := s.resolveLiveSnapshotFunc(cam); liveSnapFn != nil {
				if jpegData, err := liveSnapFn(r.Context()); err == nil && len(jpegData) > 0 {
					w.Header().Set("Content-Type", "image/jpeg")
					w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
					w.Header().Set("Content-Length", strconv.Itoa(len(jpegData)))
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write(jpegData)
					return
				}
			}
		}
	}

	if providerFunc == nil {
		if len(parts) > 1 && id == "latest" && (parts[1] == "snapshot.jpg" || parts[1] == "thumbnail.jpg" || parts[1] == "snapshot") {
			w.Header().Set("Retry-After", "2")
			http.Error(w, "Live snapshot not ready yet", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, `{"error":"sdcard recording feature not configured"}`, http.StatusNotImplemented)
		return
	}
	provider := providerFunc()
	if provider == nil {
		if len(parts) > 1 && id == "latest" && (parts[1] == "snapshot.jpg" || parts[1] == "thumbnail.jpg" || parts[1] == "snapshot") {
			w.Header().Set("Retry-After", "2")
			http.Error(w, "Camera offline", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, `{"error":"camera offline"}`, http.StatusServiceUnavailable)
		return
	}

	// If no ?camera= was specified (e.g. legacy URLs), check if the recording ID is cached on another channel.
	if cam == "" && id != "latest" {
		hasCached := func(p storage.RecordingProvider) bool {
			if fp, ok := p.(interface{ GetCachedVideoPath(string) (string, bool) }); ok {
				_, exists := fp.GetCachedVideoPath(id)
				return exists
			}
			return false
		}
		if !hasCached(provider) {
			s.channelsMu.RLock()
			channels := make([]CameraChannel, len(s.channels))
			copy(channels, s.channels)
			s.channelsMu.RUnlock()
			for _, ch := range channels {
				if ch.RecordingProvider != nil {
					if cp := ch.RecordingProvider(); cp != nil && hasCached(cp) {
						provider = cp
						break
					}
				}
			}
		}
	}

	// 1. Single recording metadata query: GET /api/sdcard/events/{id}
	if len(parts) == 1 {
		rec, err := provider.GetRecording(r.Context(), id)
		if err != nil {
			if errors.Is(err, storage.ErrStorageNotFound) {
				http.NotFound(w, r)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rec)
		return
	}

	// 2. Action query: GET /api/sdcard/events/{id}/thumbnail.jpg or video.mp4
	action := parts[1]
	switch action {
	case "snapshot.jpg", "thumbnail.jpg", "snapshot":
		var buf bytes.Buffer
		err := provider.StreamThumbnail(r.Context(), id, &buf)
		if err != nil || buf.Len() == 0 {
			if id == "latest" {
				// Signal temporary unavailability instead of returning a black placeholder JPEG,
				// so ONVIF / HKSV clients (e.g. Scrypted) retry or fall back to RTSP rather than
				// caching a solid black preview tile.
				w.Header().Set("Retry-After", "2")
				http.Error(w, "Snapshot not available yet", http.StatusServiceUnavailable)
				return
			}
			if errors.Is(err, storage.ErrStorageBusy) {
				http.Error(w, "SD card busy", http.StatusTooManyRequests)
				return
			}
			if errors.Is(err, storage.ErrFeatureDisabled) {
				http.Error(w, "Thumbnail not supported on this model", http.StatusNotImplemented)
				return
			}
			if err != nil {
				logger.Warn("SDCard", "Snapshot streaming error: %v", err)
				http.Error(w, fmt.Sprintf("Failed to load snapshot: %v", err), http.StatusInternalServerError)
			} else {
				http.Error(w, "Snapshot is empty", http.StatusNotFound)
			}
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		if id == "latest" {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=86400")
		}
		w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())

	case "video.mp4", "download.mp4", "video", "stream.mp4":
		audioParam := strings.TrimSpace(r.URL.Query().Get("audio"))
		disableAudio := audioParam == "0" || strings.EqualFold(audioParam, "false")

		// Serve cached MP4 files via http.ServeFile for instant Range request (HTTP 206) support.
		// Cached recordings include audio by default; only an explicit ?audio=0/false opt-out bypasses the cache.
		if !disableAudio {
			if fileProvider, ok := provider.(interface {
				GetCachedVideoPath(id string) (string, bool)
			}); ok {
				if path, exists := fileProvider.GetCachedVideoPath(id); exists {
					if strings.Contains(path, "..") {
						http.Error(w, "Invalid file path", http.StatusBadRequest)
						return
					}
					w.Header().Set("Content-Type", "video/mp4")
					w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", fmt.Sprintf("event_%s.mp4", id)))
					http.ServeFile(w, r, path)
					return
				}
			}
		}

		reqCtx := r.Context()
		if disableAudio {
			reqCtx = storage.WithIncludeAudio(reqCtx, false)
		}

		headersSent := false
		err := provider.StreamVideo(reqCtx, id, w, func(name string, size int64) {
			if name == "" {
				name = fmt.Sprintf("event_%s.mp4", id)
			}
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", name))
			if size > 0 {
				w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
			}
			w.WriteHeader(http.StatusOK)
			headersSent = true
		})
		if err != nil {
			if !headersSent {
				if errors.Is(err, storage.ErrStorageNotFound) {
					http.Error(w, "Recording not found", http.StatusNotFound)
					return
				}
				if errors.Is(err, storage.ErrStorageBusy) {
					http.Error(w, "SD card busy", http.StatusTooManyRequests)
					return
				}
				if errors.Is(err, storage.ErrFeatureDisabled) {
					http.Error(w, "Video download is not supported for this camera model; playback is available via RTSP", http.StatusNotImplemented)
					return
				}
			}
			if !errors.Is(err, storage.ErrTransferAborted) {
				logger.Warn("SDCard", "Video streaming error: %v", err)
			}
		}

	default:
		http.NotFound(w, r)
	}
}

// DebugCommandFunc sends a raw command to the camera and returns its replies.
type DebugCommandFunc func(cmd, action string, info map[string]interface{}, timeout time.Duration) ([]json.RawMessage, error)

// SetDebugCommandFunc enables the diagnostic endpoint /api/debug/command and
// sets the camera it talks to by default. Without it the endpoint answers 404.
func (s *Server) SetDebugCommandFunc(fn DebugCommandFunc) {
	s.channelsMu.Lock()
	defer s.channelsMu.Unlock()
	s.debugCommand = fn
}

var debugCommandName = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)

// handleAPIDebugCommand passes a single JSON command to the camera (L 625) and
// returns what the camera answers. Only "get_..." commands are accepted unless
// the request explicitly sets "write": true. Without ?camera=<path> the
// command goes to the first camera.
//
//	POST /api/debug/command[?camera=<path>]  {"cmd":"get_video_setting","action":"all","info":{},"timeout_ms":4000}
func (s *Server) handleAPIDebugCommand(w http.ResponseWriter, r *http.Request) {
	s.channelsMu.RLock()
	fn := s.debugCommand
	s.channelsMu.RUnlock()
	if fn == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"POST required"}`, http.StatusMethodNotAllowed)
		return
	}
	if cam := r.URL.Query().Get("camera"); cam != "" {
		ch, ok := s.findChannel(cam)
		if !ok {
			http.Error(w, `{"error":"unknown camera"}`, http.StatusNotFound)
			return
		}
		if ch.DebugCommandFunc == nil {
			http.Error(w, `{"error":"diagnostic commands are not available for this camera"}`, http.StatusNotFound)
			return
		}
		fn = ch.DebugCommandFunc
	}

	var req struct {
		Cmd       string                 `json:"cmd"`
		Action    string                 `json:"action"`
		Info      map[string]interface{} `json:"info"`
		TimeoutMS int                    `json:"timeout_ms"`
		Write     bool                   `json:"write"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON body"}`, http.StatusBadRequest)
		return
	}
	if !debugCommandName.MatchString(req.Cmd) {
		http.Error(w, `{"error":"invalid command name"}`, http.StatusBadRequest)
		return
	}
	if !strings.HasPrefix(req.Cmd, "get_") && !req.Write {
		http.Error(w, `{"error":"only get_ commands are allowed without \"write\": true"}`, http.StatusForbidden)
		return
	}
	timeout := time.Duration(req.TimeoutMS) * time.Millisecond
	if timeout <= 0 || timeout > 20*time.Second {
		timeout = 4 * time.Second
	}

	replies, err := fn(req.Cmd, req.Action, req.Info, timeout)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"cmd": req.Cmd, "error": err.Error()})
		return
	}
	if replies == nil {
		replies = []json.RawMessage{}
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"cmd": req.Cmd, "replies": replies})
}
