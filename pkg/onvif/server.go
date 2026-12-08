package onvif

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Afrouper/steinel-cam-bridge/pkg/events"
	"github.com/Afrouper/steinel-cam-bridge/pkg/logger"
	"github.com/Afrouper/steinel-cam-bridge/pkg/storage"

	"github.com/google/uuid"
)

const maxSOAPBodyBytes = 1 << 20 // 1 MiB limit for SOAP requests

type Server struct {
	port              int
	authUser          string
	authPass          string
	nonceManager      *NonceManager
	httpServer        *http.Server
	eventBus          *events.Bus
	deviceHandler     *DeviceHandler
	mediaHandler      *MediaHandler
	eventHandler      *EventHandler
	deviceIO          *DeviceIOHandler
	searchHandler     *SearchHandler
	replayHandler     *ReplayHandler
	recordingHandler  *RecordingHandler
	discovery         *DiscoveryServer
	recordingProvider func() storage.RecordingProvider
	liveSnapshotFunc  func(ctx context.Context) ([]byte, error)
	debugCommand      DebugCommandFunc

	channelsMu sync.RWMutex
	channels   []CameraChannel
}

func NewServer(
	port int,
	rtspPort int,
	rtspPath string,
	audioCodec string,
	deviceID string,
	productID string,
	model string,
	macAddress string,
	authUser string,
	authPass string,
	changeResFunc func(res string) error,
	rebootFunc func() error,
	setLampFunc func(mode string) error,
	setSirenFunc func(on bool) error,
	recordingProvider func() storage.RecordingProvider,
	eventBus *events.Bus,
) *Server {
	if port == 0 {
		port = 8000
	}
	if eventBus == nil {
		eventBus = events.GlobalBus
	}

	devHandler := NewDeviceHandler(deviceID, productID, model, port, rtspPort, authUser, macAddress, rebootFunc, eventBus)
	medHandler := NewMediaHandler(rtspPort, rtspPath, audioCodec, port, changeResFunc, eventBus)
	evtHandler := NewEventHandler(port, eventBus)
	ioHandler := NewDeviceIOHandler(setLampFunc, setSirenFunc)
	searchH := NewSearchHandler(recordingProvider, port)
	replayH := NewReplayHandler(rtspPort, port)
	recH := NewRecordingHandler(port)
	discServer := NewDiscoveryServer(port, deviceID)

	s := &Server{
		port:              port,
		authUser:          authUser,
		authPass:          authPass,
		nonceManager:      NewNonceManager(5 * time.Minute),
		eventBus:          eventBus,
		deviceHandler:     devHandler,
		mediaHandler:      medHandler,
		eventHandler:      evtHandler,
		deviceIO:          ioHandler,
		searchHandler:     searchH,
		replayHandler:     replayH,
		recordingHandler:  recH,
		discovery:         discServer,
		recordingProvider: recordingProvider,
	}

	s.deviceHandler.SetChannelsFunc(s.Channels)

	// Register initial channel
	s.channels = []CameraChannel{
		{
			Index:             1,
			Name:              "MainStream",
			Path:              rtspPath,
			AudioCodec:        audioCodec,
			Resolution:        "1080p",
			ChangeResFunc:     changeResFunc,
			SetLampFunc:       setLampFunc,
			SetSirenFunc:      setSirenFunc,
			RecordingProvider: recordingProvider,
			EventBus:          eventBus,
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/onvif/device_service", s.handleSOAP)
	mux.HandleFunc("/onvif/media_service", s.handleSOAP)
	mux.HandleFunc("/onvif/event_service", s.handleSOAP)
	mux.HandleFunc("/onvif/deviceio_service", s.handleSOAP)
	mux.HandleFunc("/onvif/search_service", s.handleSOAP)
	mux.HandleFunc("/onvif/replay_service", s.handleSOAP)
	mux.HandleFunc("/onvif/recording_service", s.handleSOAP)
	mux.HandleFunc("/api/cameras", s.withBasicAuth(s.handleAPICameras))
	mux.HandleFunc("/api/cameras/", s.withBasicAuth(s.handleAPICameraSubroute))
	mux.HandleFunc("/api/status", s.withBasicAuth(s.handleAPIStatus))
	mux.HandleFunc("/api/light", s.withBasicAuth(s.handleAPILight))
	mux.HandleFunc("/api/debug/command", s.withBasicAuth(s.handleAPIDebugCommand))
	mux.HandleFunc("/api/sdcard/events", s.withBasicAuth(s.handleAPISDCardEvents))
	mux.HandleFunc("/api/sdcard/events/", s.withBasicAuth(s.handleAPISDCardItem))

	s.httpServer = &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	return s
}

func (s *Server) Start(ctx context.Context) error {
	if s.authUser != "" {
		logger.Info("ONVIF", "🚀 ONVIF Profile S/T Server listening at http://0.0.0.0:%d/onvif/device_service (Auth: user '%s')", s.port, s.authUser)
	} else {
		logger.Info("ONVIF", "🚀 ONVIF Profile S/T Server listening at http://0.0.0.0:%d/onvif/device_service", s.port)
	}

	// Start WS-Discovery in background
	go func() {
		if err := s.discovery.Start(ctx); err != nil {
			logger.Warn("WS-Discovery", "⚠️ Discovery error: %v", err)
		}
	}()

	// Start HTTP Server in background
	go func() {
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Warn("ONVIF", "⚠️ HTTP server error: %v", err)
		}
	}()

	return nil
}

func (s *Server) Close() {
	if s.httpServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.httpServer.Shutdown(ctx)
	}
}

// AddChannel registers an additional camera channel on the ONVIF server.
func (s *Server) AddChannel(ch CameraChannel) {
	s.channelsMu.Lock()
	s.channels = append(s.channels, ch)
	s.channelsMu.Unlock()

	s.mediaHandler.AddChannel(ch)
	s.eventHandler.AddSource(fmt.Sprintf("VideoSourceConfig_%d", ch.Index), ch.EventBus)
}

// SetChannels replaces all camera channels on the ONVIF server.
func (s *Server) SetChannels(channels []CameraChannel) {
	s.channelsMu.Lock()
	s.channels = make([]CameraChannel, len(channels))
	copy(s.channels, channels)
	s.channelsMu.Unlock()

	s.mediaHandler.SetChannels(channels)
	for _, ch := range channels {
		s.eventHandler.AddSource(fmt.Sprintf("VideoSourceConfig_%d", ch.Index), ch.EventBus)
	}
}

// Channels returns a copy of all registered camera channels with resolved live video codecs.
func (s *Server) Channels() []CameraChannel {
	s.channelsMu.RLock()
	defer s.channelsMu.RUnlock()
	return cloneChannelsWithCodec(s.channels)
}

// RecordingProvider returns the primary RecordingProvider resolved for ONVIF search and default REST queries.
func (s *Server) RecordingProvider() storage.RecordingProvider {
	if s.recordingProvider == nil {
		return nil
	}
	return s.recordingProvider()
}

// SetLiveSnapshotFunc registers the primary live JPEG snapshot generator for
// GET /api/sdcard/events/latest/snapshot.jpg.
func (s *Server) SetLiveSnapshotFunc(fn func(ctx context.Context) ([]byte, error)) {
	s.channelsMu.Lock()
	defer s.channelsMu.Unlock()
	s.liveSnapshotFunc = fn
}

// HTTPHandler returns the underlying HTTP handler for testing and inspection.
func (s *Server) HTTPHandler() http.Handler {
	if s.httpServer == nil {
		return nil
	}
	return s.httpServer.Handler
}

// SetTimeFunc registers the callback for handling SetSystemDateAndTime requests.
func (s *Server) SetTimeFunc(f func(t time.Time, tz string) error) {
	if s.deviceHandler != nil {
		s.deviceHandler.SetTimeFunc(f)
	}
}

func (s *Server) findChannel(nameOrPath string) (CameraChannel, bool) {
	s.channelsMu.RLock()
	defer s.channelsMu.RUnlock()
	for _, ch := range s.channels {
		if strings.EqualFold(ch.Path, nameOrPath) || strings.EqualFold(ch.Name, nameOrPath) {
			return ch, true
		}
	}
	return CameraChannel{}, false
}

var preAuthActionSet = map[string]bool{
	"GetSystemDateAndTime":   true,
	"GetCapabilities":        true,
	"GetServices":            true,
	"GetServiceCapabilities": true,
	"GetEndpointReference":   true,
	"GetScopes":              true,
	"GetDiscoveryMode":       true,
	"GetWsdlUrl":             true,
}

// extractSOAPOperation parses the SOAP XML (Envelope or bare operation element) and returns
// the local element name of the operation inside Body (or the root element if no Envelope is used).
func extractSOAPOperation(reqStr string) string {
	dec := xml.NewDecoder(strings.NewReader(reqStr))
	inEnvelope := false
	inBody := false
	for {
		tok, err := dec.Token()
		if err != nil {
			return ""
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if !inEnvelope {
			if se.Name.Local == "Envelope" {
				inEnvelope = true
				continue
			}
			// Bare XML operation fragment without SOAP Envelope
			return se.Name.Local
		}
		if !inBody {
			if se.Name.Local == "Body" {
				inBody = true
			}
			continue
		}
		// First start element inside <Body> is the SOAP operation
		return se.Name.Local
	}
}

func extractActionName(action string) string {
	action = strings.Trim(strings.TrimSpace(action), `"`)
	if idx := strings.LastIndexAny(action, "/#"); idx >= 0 {
		action = action[idx+1:]
	}
	return strings.TrimSpace(action)
}

// isPreAuthAction checks if the SOAP request is an ONVIF Core Spec PRE_AUTH operation.
func isPreAuthAction(action, reqStr string) bool {
	if bodyOp := extractSOAPOperation(reqStr); bodyOp != "" {
		return preAuthActionSet[bodyOp]
	}
	if actOp := extractActionName(action); actOp != "" {
		return preAuthActionSet[actOp]
	}
	return false
}

// authenticateSOAP validates incoming SOAP requests against configured credentials.
// Returns true if authenticated or exempt, false if authentication failed (401 response sent).
func (s *Server) authenticateSOAP(w http.ResponseWriter, r *http.Request, action, reqStr string) bool {
	if s.authUser == "" {
		return true
	}

	// Exempt discovery and time sync from authentication (mandated by ONVIF Core Spec PRE_AUTH class)
	if isPreAuthAction(action, reqStr) {
		return true
	}

	authHeader := r.Header.Get("Authorization")
	var isStale bool
	var digestFailReason string

	// 1. Try HTTP Digest Auth Header (RFC 2617, mandated by ONVIF Core Spec 5.1.2)
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(authHeader)), "digest ") {
		status, reason := ValidateDigestAuthWithReason(r.Method, r.URL.Path, r.Host, authHeader, s.authUser, s.authPass, ONVIFAuthRealm, s.nonceManager)
		if status == AuthStatusSuccess {
			return true
		}
		if status == AuthStatusStale {
			isStale = true
		}
		digestFailReason = reason
	}

	// 2. Try HTTP Basic Auth Header (used by simple HTTP clients)
	if user, pass, ok := r.BasicAuth(); ok {
		if subtle.ConstantTimeCompare([]byte(user), []byte(s.authUser)) == 1 &&
			subtle.ConstantTimeCompare([]byte(pass), []byte(s.authPass)) == 1 {
			return true
		}
	}

	// 3. Try WS-Security UsernameToken (used by ODM & ONVIF SOAP clients)
	tok, _ := ExtractUsernameToken(reqStr)
	if ValidateWSSecurity(tok, s.authUser, s.authPass) {
		return true
	}

	if digestFailReason != "" {
		logger.Debug("ONVIF", "🔒 Digest Auth rejected:\n%s\n  - Source: %s", digestFailReason, r.RemoteAddr)
	}
	logger.Warn("ONVIF", "🔒 Authentication failure from %s for action '%s' on %s (Auth: %s)",
		r.RemoteAddr, action, r.URL.Path, RedactAuthHeader(authHeader))

	nonce := s.nonceManager.Generate()
	staleAttr := ""
	if isStale {
		staleAttr = `, stale=true`
	}
	w.Header().Add("WWW-Authenticate", fmt.Sprintf(`Digest realm="%s", nonce="%s", qop="auth", algorithm=MD5%s`, ONVIFAuthRealm, nonce, staleAttr))
	w.Header().Add("WWW-Authenticate", fmt.Sprintf(`Basic realm="%s"`, ONVIFAuthRealm))
	w.Header().Set("Content-Type", "application/soap+xml; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(FormatSOAPNotAuthorizedFault()))
	return false
}

func (s *Server) handleSOAP(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSOAPBodyBytes)
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "Request Entity Too Large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	reqStr := string(bodyBytes)
	action := r.Header.Get("SOAPAction")
	subID := r.URL.Query().Get("sub")
	host := r.Host
	path := r.URL.Path

	logger.Trace("ONVIF", "SOAP request path=%s action=%s", path, action)

	if !s.authenticateSOAP(w, r, action, reqStr) {
		return
	}

	var innerResp string
	var handleErr error

	switch {
	case strings.HasSuffix(path, "device_service"):
		innerResp, handleErr = s.deviceHandler.Handle(action, reqStr, host)
	case strings.HasSuffix(path, "media_service"):
		innerResp, handleErr = s.mediaHandler.Handle(action, reqStr, host)
	case strings.HasSuffix(path, "event_service"):
		innerResp, handleErr = s.eventHandler.HandleContext(r.Context(), action, reqStr, host, subID)
	case strings.HasSuffix(path, "deviceio_service"):
		innerResp, handleErr = s.deviceIO.Handle(action, reqStr)
	case strings.HasSuffix(path, "search_service"):
		innerResp, handleErr = s.searchHandler.Handle(action, reqStr, host)
	case strings.HasSuffix(path, "replay_service"):
		innerResp, handleErr = s.replayHandler.Handle(action, reqStr, host)
	case strings.HasSuffix(path, "recording_service"):
		innerResp, handleErr = s.recordingHandler.Handle(action, reqStr, host)
	default:
		// Fallback detection by content
		if strings.Contains(reqStr, "GetDeviceInformation") || strings.Contains(reqStr, "GetCapabilities") || strings.Contains(reqStr, "GetServices") {
			innerResp, handleErr = s.deviceHandler.Handle(action, reqStr, host)
		} else if strings.Contains(reqStr, "GetProfiles") || strings.Contains(reqStr, "GetStreamUri") {
			innerResp, handleErr = s.mediaHandler.Handle(action, reqStr, host)
		} else if strings.Contains(reqStr, "PullMessages") || strings.Contains(reqStr, "CreatePullPointSubscription") {
			innerResp, handleErr = s.eventHandler.HandleContext(r.Context(), action, reqStr, host, subID)
		} else if strings.Contains(reqStr, "FindRecordings") || strings.Contains(reqStr, "GetRecordingSummary") || strings.Contains(reqStr, "GetRecordingSearchResults") {
			innerResp, handleErr = s.searchHandler.Handle(action, reqStr, host)
		} else if strings.Contains(reqStr, "GetReplayUri") || strings.Contains(reqStr, "GetReplayConfiguration") {
			innerResp, handleErr = s.replayHandler.Handle(action, reqStr, host)
		} else if strings.Contains(reqStr, "GetRecordings") || strings.Contains(reqStr, "GetRecordingConfiguration") {
			innerResp, handleErr = s.recordingHandler.Handle(action, reqStr, host)
		} else {
			innerResp, handleErr = s.deviceHandler.Handle(action, reqStr, host)
		}
	}

	if handleErr != nil || innerResp == "" {
		logger.Warn("ONVIF", "⚠️ Unhandled SOAP action '%s' on %s (error: %v)", action, path, handleErr)
		w.Header().Set("Content-Type", "application/soap+xml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(wrapSOAPFault(action, handleErr)))
		return
	}

	w.Header().Set("Content-Type", "application/soap+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(wrapSOAPResponse(innerResp)))
}

func wrapSOAPResponse(innerXML string) string {
	msgID := "urn:uuid:" + uuid.New().String()
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:a="http://www.w3.org/2005/08/addressing" xmlns:tt="http://www.onvif.org/ver10/schema" xmlns:tds="http://www.onvif.org/ver10/device/wsdl" xmlns:trt="http://www.onvif.org/ver10/media/wsdl" xmlns:tev="http://www.onvif.org/ver10/events/wsdl" xmlns:tio="http://www.onvif.org/ver10/deviceIO/wsdl" xmlns:wsnt="http://docs.oasis-open.org/wsn/b-2">
  <s:Header>
    <a:MessageID>%s</a:MessageID>
    <a:To>http://www.w3.org/2005/08/addressing/anonymous</a:To>
  </s:Header>
  <s:Body>
    %s
  </s:Body>
</s:Envelope>`, msgID, innerXML)
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func wrapSOAPFault(action string, err error) string {
	errMsg := "Action not supported"
	if err != nil {
		errMsg = err.Error()
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:a="http://www.w3.org/2005/08/addressing">
  <s:Body>
    <s:Fault>
      <s:Code><s:Value>s:Receiver</s:Value></s:Code>
      <s:Reason><s:Text xml:lang="en">%s: %s</s:Text></s:Reason>
    </s:Fault>
  </s:Body>
</s:Envelope>`, xmlEscape(action), xmlEscape(errMsg))
}
