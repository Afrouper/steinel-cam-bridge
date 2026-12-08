package rtsp

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Afrouper/steinel-cam-bridge/pkg/logger"
	"github.com/bluenviron/gortsplib/v4"
	"github.com/bluenviron/gortsplib/v4/pkg/description"
	"github.com/bluenviron/gortsplib/v4/pkg/format"
	"github.com/bluenviron/gortsplib/v4/pkg/format/rtph264"
	"github.com/bluenviron/gortsplib/v4/pkg/format/rtph265"
	"github.com/bluenviron/gortsplib/v4/pkg/format/rtpmpeg4audio"
	"github.com/bluenviron/mediacommon/pkg/codecs/mpeg4audio"
	"github.com/pion/rtp"
)

// MediaStream defines the common interface for streaming video/audio and handling client callbacks.
// Both *Stream (individual path stream) and *Server (primary stream facade) implement MediaStream.
type MediaStream interface {
	WriteVideoPacket(pkt *rtp.Packet)
	WriteAACFrame(au []byte, pts time.Duration)
	WriteAudioPacket(pkt *rtp.Packet)
	GetAudioCodec() string
	SetAudioBackchannelHandler(handler AudioBackchannelHandler)
	SetOnPlayHandler(handler OnPlayHandler)
	ActiveClients() int64
	VideoCodec() string
	SetVideoCodec(codec string) bool
	SetH264Parameters(sps, pps []byte)
	SetH265Parameters(vps, sps, pps []byte)
}

var _ MediaStream = (*Stream)(nil)
var _ MediaStream = (*Server)(nil)

// Stream encapsulates the media tracks, encoding and client state for a single camera RTSP stream.
type Stream struct {
	pathName                  string
	serverStream              *gortsplib.ServerStream
	session                   *description.Session
	videoFormat               *format.H264
	h265Format                *format.H265
	h264SPS, h264PPS          []byte
	h265VPS, h265SPS, h265PPS []byte
	videoCodec                string // "h264" (default) or "h265"
	gortspServer              *gortsplib.Server
	audioCodec                string
	audioFormat               format.Format
	aacRTPEncoder             *rtpmpeg4audio.Encoder
	backchannelFormat         *format.G711
	videoMedia                *description.Media
	audioMedia                *description.Media
	backchannelMedia          *description.Media
	audioBackchannelHandler   AudioBackchannelHandler
	onPlayHandler             OnPlayHandler
	onDescribeHandler         OnDescribeHandler
	backchannelPacketCount    atomic.Uint64
	activeClients             atomic.Int64
	playingSessions           sync.Map // *gortsplib.ServerSession -> struct{}
	backchannelMu             sync.Mutex
	audioMu                   sync.Mutex
	activeTalkSession         *gortsplib.ServerSession
	lastTalkTime              time.Time
	video                     *videoPipe
	holdStop                  chan struct{}
	mu                        sync.RWMutex
}

// NewStream creates and configures a new Stream instance for a given path and audio codec.
func NewStream(pathName string, audioCodec string) (*Stream, error) {
	pathName = strings.TrimPrefix(pathName, "/")
	if pathName == "" {
		pathName = "steinel"
	}
	audioCodec = strings.ToLower(strings.TrimSpace(audioCodec))
	if audioCodec == "" {
		audioCodec = "aac"
	}

	// 1. Setup H.264 video format (Main Live Feed)
	vFormat := &format.H264{
		PayloadTyp:        96,
		PacketizationMode: 1,
	}
	vMedia := &description.Media{
		Type:    description.MediaTypeVideo,
		Formats: []format.Format{vFormat},
	}

	// 2. Setup Audio format (AAC, PCMU or none)
	var aFormat format.Format
	var aacEncoder *rtpmpeg4audio.Encoder

	if IsAudioDisabled(audioCodec) {
		// Video-only stream: no microphone track and no talk-back channel.
		return &Stream{
			pathName:    pathName,
			session:     &description.Session{Medias: []*description.Media{vMedia}},
			videoFormat: vFormat,
			videoCodec:  VideoCodecH264,
			audioCodec:  AudioCodecNone,
			videoMedia:  vMedia,
			video:       newVideoPipe(),
		}, nil
	}

	if audioCodec == "pcmu" {
		aFormat = &format.G711{
			MULaw:        true,
			SampleRate:   8000,
			ChannelCount: 1,
		}
	} else {
		audioCodec = "aac"
		aacConf := &mpeg4audio.Config{
			Type:         mpeg4audio.ObjectTypeAACLC,
			SampleRate:   16000,
			ChannelCount: 1,
		}
		aacFmt := &format.MPEG4Audio{
			PayloadTyp:       97,
			Config:           aacConf,
			SizeLength:       13,
			IndexLength:      3,
			IndexDeltaLength: 3,
		}
		var err error
		aacEncoder, err = aacFmt.CreateEncoder()
		if err != nil {
			return nil, fmt.Errorf("failed to create aac rtp encoder for stream '%s': %w", pathName, err)
		}
		aFormat = aacFmt
	}

	aMedia := &description.Media{
		Type:    description.MediaTypeAudio,
		Formats: []format.Format{aFormat},
	}

	// 3. Setup PCMU Audio Backchannel format (Client Microphone -> Camera Speaker)
	bcFormat := &format.G711{
		MULaw:        true,
		SampleRate:   8000,
		ChannelCount: 1,
	}
	bcMedia := &description.Media{
		Type:          description.MediaTypeAudio,
		Formats:       []format.Format{bcFormat},
		IsBackChannel: true,
	}

	meds := &description.Session{
		Medias: []*description.Media{vMedia, aMedia, bcMedia},
	}

	return &Stream{
		pathName:          pathName,
		session:           meds,
		videoFormat:       vFormat,
		videoCodec:        VideoCodecH264,
		audioCodec:        audioCodec,
		audioFormat:       aFormat,
		aacRTPEncoder:     aacEncoder,
		backchannelFormat: bcFormat,
		videoMedia:        vMedia,
		audioMedia:        aMedia,
		backchannelMedia:  bcMedia,
		video:             newVideoPipe(),
	}, nil
}

// AudioCodecNone is the audio codec value of a video-only stream.
const AudioCodecNone = "none"

// IsAudioDisabled reports whether the configured audio codec switches audio off.
func IsAudioDisabled(audioCodec string) bool {
	switch strings.ToLower(strings.TrimSpace(audioCodec)) {
	case "none", "off", "aus", "disabled":
		return true
	}
	return false
}

// SetVideoOptions configures instant start for late joiners and how long the
// last keyframe is repeated while the camera is away (0 disables holding).
func (st *Stream) SetVideoOptions(instantStart bool, holdLastFrame time.Duration) {
	st.video.mu.Lock()
	defer st.video.mu.Unlock()
	st.video.instantStart = instantStart
	st.video.holdMax = holdLastFrame
}

// VideoSize returns the picture size found in the camera's H.264 stream and
// the time it was first seen (zero values while unknown).
func (st *Stream) VideoSize() (width int, height int, since time.Time) {
	st.video.mu.Lock()
	defer st.video.mu.Unlock()
	return st.video.width, st.video.height, st.video.sizeSince
}

// VideoStats describes the state of the video pipeline for diagnostics.
type VideoStats struct {
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Live        bool   `json:"live"`
	Holding     bool   `json:"holding_last_frame"`
	HoldExpired bool   `json:"hold_expired"`
	HoldFrames  uint64 `json:"hold_frames"`
	JoinBursts  uint64 `json:"instant_starts"`
	Restarts    uint64 `json:"source_restarts"`
	CachedPkts  int    `json:"cached_packets"`
	CachedBytes int    `json:"cached_bytes"`
}

// VideoStats returns a snapshot of the video pipeline counters.
func (st *Stream) VideoStats() VideoStats {
	st.video.mu.Lock()
	defer st.video.mu.Unlock()
	v := st.video
	return VideoStats{
		Width:       v.width,
		Height:      v.height,
		Live:        !v.lastLiveAt.IsZero() && time.Since(v.lastLiveAt) < liveWindow,
		Holding:     v.holdActive,
		HoldExpired: v.holdTimedOut,
		HoldFrames:  v.holdFrames,
		JoinBursts:  v.joinBursts,
		Restarts:    v.restarts,
		CachedPkts:  len(v.gop),
		CachedBytes: v.gopBytes,
	}
}

// runHoldLoop repeats the last keyframe while the camera delivers nothing, so
// that connected clients keep their session and resume without reconnecting.
func (st *Stream) runHoldLoop(stop <-chan struct{}) {
	ticker := time.NewTicker(holdTickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-ticker.C:
			st.mu.RLock()
			sStream := st.serverStream
			vMedia := st.videoMedia
			st.mu.RUnlock()
			if sStream == nil {
				continue
			}
			st.video.mu.Lock()
			for _, pkt := range st.video.holdFrame(now) {
				_ = sStream.WritePacketRTP(vMedia, pkt)
			}
			st.video.mu.Unlock()
		}
	}
}

// initServerStream binds the stream to a running gortsplib.Server.
func (st *Stream) initServerStream(srv *gortsplib.Server) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if srv != nil {
		st.gortspServer = srv
	}
	if st.serverStream == nil && srv != nil {
		st.serverStream = gortsplib.NewServerStream(srv, st.session)
		st.video.mu.Lock()
		st.video.onHoldChange = func(active bool) {
			if active {
				logger.Warn("RTSP", "🧊 No video from camera on '%s': holding last picture for connected clients", st.pathName)
			} else {
				logger.Info("RTSP", "▶️ Live video resumed on '%s'", st.pathName)
			}
		}
		st.video.onHoldTimeout = func() {
			logger.Warn("RTSP", "⏹️ Still no video from camera on '%s': no longer repeating the last picture", st.pathName)
		}
		st.video.mu.Unlock()
		st.holdStop = make(chan struct{})
		go st.runHoldLoop(st.holdStop)
	}
}

// Supported RTSP video codecs.
const (
	VideoCodecH264 = "h264"
	VideoCodecH265 = "h265"
)

// VideoCodec returns the video codec currently announced in the SDP ("h264" or "h265").
func (st *Stream) VideoCodec() string {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.videoCodec
}

// SetVideoCodec switches the announced video track between H.264 and H.265.
//
// Some Steinel L 620 / Xiongmai firmwares deliver H.265 on the native Sofia stream even though
// Simplify.Encode reports H.264. Announcing H.264 in the SDP for an HEVC bitstream makes every
// decoder fail ("data partitioning is not implemented", "missing picture in access unit").
//
// Because the SDP of a gortsplib.ServerStream is immutable, a codec change replaces the
// ServerStream. Clients connected to the old stream are disconnected and reconnect with the
// new SDP (Frigate / go2rtc / Scrypted do this automatically). Returns true if the codec changed.
func (st *Stream) SetVideoCodec(codec string) bool {
	codec = strings.ToLower(strings.TrimSpace(codec))
	if codec != VideoCodecH265 {
		codec = VideoCodecH264
	}

	st.mu.Lock()
	if st.videoCodec == codec {
		st.mu.Unlock()
		return false
	}

	var vFormat format.Format
	if codec == VideoCodecH265 {
		st.videoFormat = nil
		st.h265Format = &format.H265{
			PayloadTyp: 96,
			VPS:        bytes.Clone(st.h265VPS),
			SPS:        bytes.Clone(st.h265SPS),
			PPS:        bytes.Clone(st.h265PPS),
		}
		vFormat = st.h265Format
	} else {
		st.h265Format = nil
		st.videoFormat = &format.H264{
			PayloadTyp:        96,
			PacketizationMode: 1,
			SPS:               bytes.Clone(st.h264SPS),
			PPS:               bytes.Clone(st.h264PPS),
		}
		vFormat = st.videoFormat
	}
	vMedia := &description.Media{
		Type:    description.MediaTypeVideo,
		Formats: []format.Format{vFormat},
	}
	medias := []*description.Media{vMedia}
	if st.audioMedia != nil {
		medias = append(medias, st.audioMedia)
	}
	if st.backchannelMedia != nil {
		medias = append(medias, st.backchannelMedia)
	}

	oldStream := st.serverStream
	st.videoCodec = codec
	st.videoMedia = vMedia
	st.session = &description.Session{Medias: medias}
	st.serverStream = nil
	if st.gortspServer != nil {
		st.serverStream = gortsplib.NewServerStream(st.gortspServer, st.session)
	}
	st.video.mu.Lock()
	st.video.setCodec(codec, time.Now())
	st.video.mu.Unlock()
	st.mu.Unlock()

	if oldStream != nil {
		// Disconnects clients that negotiated the old codec; they reconnect with the new SDP.
		oldStream.Close()
	}
	logger.Info("RTSP", "🔁 Video track of stream '%s' switched to %s (connected clients must reconnect)", st.pathName, strings.ToUpper(codec))
	return true
}

// SetH265Parameters updates the VPS, SPS and PPS of the H.265 video track (sprop-vps/sps/pps in the SDP).
// Slices are defensively cloned and cached so SetVideoCodec("h265") can announce them immediately.
func (st *Stream) SetH265Parameters(vps, sps, pps []byte) {
	if len(vps) == 0 || len(sps) == 0 || len(pps) == 0 {
		return
	}

	st.mu.RLock()
	unchanged := bytes.Equal(st.h265VPS, vps) && bytes.Equal(st.h265SPS, sps) && bytes.Equal(st.h265PPS, pps)
	st.mu.RUnlock()
	if unchanged {
		return
	}

	vpsCopy := bytes.Clone(vps)
	spsCopy := bytes.Clone(sps)
	ppsCopy := bytes.Clone(pps)

	st.mu.Lock()
	st.h265VPS = vpsCopy
	st.h265SPS = spsCopy
	st.h265PPS = ppsCopy
	f := st.h265Format
	st.mu.Unlock()

	if f != nil {
		f.SafeSetParams(bytes.Clone(vpsCopy), bytes.Clone(spsCopy), bytes.Clone(ppsCopy))
	}
}

// ResetVideoParameters clears cached out-of-band SPS/PPS/VPS parameter sets when switching
// between camera streams of different resolutions (e.g. Main 1080p <-> Extra1 360p) while idle,
// so subsequent DESCRIBE responses do not advertise stale picture dimensions before the new stream starts.
func (st *Stream) ResetVideoParameters() {
	st.mu.Lock()
	st.h264SPS, st.h264PPS = nil, nil
	st.h265VPS, st.h265SPS, st.h265PPS = nil, nil, nil
	f264 := st.videoFormat
	f265 := st.h265Format
	st.mu.Unlock()

	if f264 != nil {
		f264.SafeSetParams(nil, nil)
	}
	if f265 != nil {
		f265.SafeSetParams(nil, nil, nil)
	}
}

// HasVideoParameters reports whether out-of-band video parameter sets (SPS/PPS or VPS/SPS/PPS)
// have already been learned for the currently active video codec.
func (st *Stream) HasVideoParameters() bool {
	st.mu.RLock()
	defer st.mu.RUnlock()
	if st.videoCodec == VideoCodecH265 {
		return len(st.h265VPS) > 0 && len(st.h265SPS) > 0 && len(st.h265PPS) > 0
	}
	return len(st.h264SPS) > 0 && len(st.h264PPS) > 0
}

// SetOnDescribeHandler registers a callback executed during RTSP DESCRIBE before reading
// serverStream, allowing on-demand camera drivers to warm the stream and settle codec/SDP
// parameters so single-shot players (such as VLC Desktop) never get disconnected on first play.
func (st *Stream) SetOnDescribeHandler(handler OnDescribeHandler) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.onDescribeHandler = handler
}

func (st *Stream) runOnDescribe() {
	st.mu.RLock()
	handler := st.onDescribeHandler
	st.mu.RUnlock()
	if handler != nil {
		handler()
	}
}

// Close closes the underlying ServerStream.
func (st *Stream) Close() {
	st.mu.Lock()
	stream := st.serverStream
	st.serverStream = nil
	if st.holdStop != nil {
		close(st.holdStop)
		st.holdStop = nil
	}
	st.mu.Unlock()

	if stream != nil {
		stream.Close()
	}
}

// PathName returns the registered RTSP path of this stream.
func (st *Stream) PathName() string {
	return st.pathName
}

// GetAudioCodec returns the configured audio codec ("aac", "pcmu" or "none").
func (st *Stream) GetAudioCodec() string {
	return st.audioCodec
}

// SetAudioBackchannelHandler registers a callback for received backchannel RTP packets.
func (st *Stream) SetAudioBackchannelHandler(handler AudioBackchannelHandler) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.audioBackchannelHandler = handler
}

// SetOnPlayHandler registers a callback executed when a client starts playing this stream.
func (st *Stream) SetOnPlayHandler(handler OnPlayHandler) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.onPlayHandler = handler
}

// ActiveClients returns the number of currently playing sessions for this stream.
func (st *Stream) ActiveClients() int64 {
	cnt := st.activeClients.Load()
	if cnt < 0 {
		return 0
	}
	return cnt
}

// WriteVideoPacket forwards a video RTP packet (H.264 or H.265) to all clients connected to this stream.
func (st *Stream) WriteVideoPacket(pkt *rtp.Packet) {
	st.mu.RLock()
	sStream := st.serverStream
	vMedia := st.videoMedia
	vCodec := st.videoCodec
	st.mu.RUnlock()

	if sStream == nil || pkt == nil || vMedia == nil {
		return
	}

	st.video.mu.Lock()
	out := st.video.ingest(pkt, time.Now())
	var (
		vps, sps, pps []byte
		gotParams     bool
	)
	if out != nil {
		if vCodec == VideoCodecH265 {
			vps, sps, pps, gotParams = st.video.takeH265Params()
		} else {
			sps, pps, gotParams = st.video.takeParams()
		}
	}
	st.video.mu.Unlock()

	if out == nil {
		return
	}
	if gotParams {
		// Advertise the parameter sets in the SDP so clients (Scrypted, HomeKit,
		// Home Assistant, VLC, Frigate) can initialize their H.264/H.265 decoder immediately.
		if vCodec == VideoCodecH265 {
			st.SetH265Parameters(vps, sps, pps)
		} else {
			st.SetH264Parameters(sps, pps)
		}
	}
	_ = sStream.WritePacketRTP(vMedia, out)
}

// sendJoinBurst queues the current group of pictures for a session that is
// about to start playing, so it can show a picture without waiting for the
// camera's next keyframe. It must be called from within the OnPlay callback:
// gortsplib queues the packets and flushes them right after the PLAY response.
func (st *Stream) sendJoinBurst(sess *gortsplib.ServerSession) bool {
	if tr := sess.SetuppedTransport(); tr == nil || *tr == gortsplib.TransportUDPMulticast {
		return false
	}
	st.mu.RLock()
	vMedia := st.videoMedia
	st.mu.RUnlock()
	if vMedia == nil {
		return false
	}

	hasVideo := false
	for _, m := range sess.SetuppedMedias() {
		if m == vMedia {
			hasVideo = true
			break
		}
	}
	if !hasVideo {
		return false
	}

	st.video.mu.Lock()
	burst := st.video.joinBurst(time.Now())
	st.video.mu.Unlock()
	if len(burst) == 0 {
		return false
	}
	for _, pkt := range burst {
		_ = sess.WritePacketRTP(vMedia, pkt)
	}
	logger.Debug("RTSP", "⚡ Instant start: sent %d cached packets to new client on '%s'", len(burst), st.pathName)
	return true
}

// WriteAACFrame encodes and writes an AAC frame to all clients connected to this stream.
func (st *Stream) WriteAACFrame(au []byte, pts time.Duration) {
	st.mu.RLock()
	sStream := st.serverStream
	aMedia := st.audioMedia
	enc := st.aacRTPEncoder
	st.mu.RUnlock()

	if sStream == nil || enc == nil || len(au) == 0 || aMedia == nil {
		return
	}

	st.audioMu.Lock()
	pkts, err := enc.Encode([][]byte{au})
	st.audioMu.Unlock()
	if err != nil {
		return
	}

	ts := uint32((pts * 16) / time.Millisecond)
	for _, pkt := range pkts {
		pkt.Timestamp = ts
		_ = sStream.WritePacketRTP(aMedia, pkt)
	}
}

// WriteAudioPacket forwards an audio RTP packet (PCMU or AAC) to all clients connected to this stream.
func (st *Stream) WriteAudioPacket(pkt *rtp.Packet) {
	if pkt == nil {
		return
	}
	st.mu.RLock()
	sStream := st.serverStream
	aMedia := st.audioMedia
	aCodec := st.audioCodec
	st.mu.RUnlock()

	if sStream == nil || aMedia == nil {
		return
	}
	cp := *pkt
	if aCodec == "pcmu" {
		cp.PayloadType = 0
	} else {
		cp.PayloadType = 97
	}
	_ = sStream.WritePacketRTP(aMedia, &cp)
}

// SetH264Parameters dynamically updates the SPS and PPS parameter sets for the H.264 video track.
// Subsequent RTSP DESCRIBE requests return sprop-parameter-sets and profile-level-id in the SDP.
// Slices are defensively cloned and cached so SetVideoCodec("h264") can announce them immediately.
func (st *Stream) SetH264Parameters(sps, pps []byte) {
	if len(sps) == 0 || len(pps) == 0 {
		return
	}

	st.mu.RLock()
	unchanged := bytes.Equal(st.h264SPS, sps) && bytes.Equal(st.h264PPS, pps)
	st.mu.RUnlock()
	if unchanged {
		return
	}

	spsCopy := bytes.Clone(sps)
	ppsCopy := bytes.Clone(pps)

	st.mu.Lock()
	st.h264SPS = spsCopy
	st.h264PPS = ppsCopy
	f := st.videoFormat
	st.mu.Unlock()

	if f != nil {
		f.SafeSetParams(bytes.Clone(spsCopy), bytes.Clone(ppsCopy))
	}
}

// handlePlay tracks an active client session and triggers the OnPlay callback.
func (st *Stream) handlePlay(path string, sess *gortsplib.ServerSession) {
	if sess != nil {
		if _, loaded := st.playingSessions.LoadOrStore(sess, struct{}{}); loaded {
			return
		}
		count := st.activeClients.Add(1)
		logger.Debug("RTSP", "▶️ Client connected and playing stream (%s, active clients: %d)", path, count)
		if count == 1 {
			logger.Info("RTSP", "▶️ Stream active (client connected: %s)", path)
		}
		if st.sendJoinBurst(sess) {
			return
		}
	}

	st.mu.RLock()
	handler := st.onPlayHandler
	st.mu.RUnlock()
	if handler != nil {
		go handler()
	}
}

// handleBackchannelPacket handles an incoming backchannel RTP packet.
func (st *Stream) handleBackchannelPacket(medi *description.Media, pkt *rtp.Packet, source string, sess *gortsplib.ServerSession) {
	if st.backchannelMedia == nil {
		return // video-only stream: no talk-back
	}
	if medi == nil || medi == st.backchannelMedia || medi.IsBackChannel {
		// Single-talker exclusivity per stream
		now := time.Now()
		st.backchannelMu.Lock()
		if st.activeTalkSession == nil || (st.activeTalkSession != sess && now.Sub(st.lastTalkTime) > 2*time.Second) {
			st.activeTalkSession = sess
			st.lastTalkTime = now
			logger.Info("RTSP", "🎙️ Audio backchannel acquired by session (%s) for stream '%s'", source, st.pathName)
		} else if st.activeTalkSession != sess {
			st.backchannelMu.Unlock()
			logger.Trace("RTSP", "🎙️ Audio backchannel busy: dropping packet from secondary session (%s) for stream '%s'", source, st.pathName)
			return
		}
		st.lastTalkTime = now
		st.backchannelMu.Unlock()

		cnt := st.backchannelPacketCount.Add(1)
		if cnt == 1 {
			logger.Info("RTSP", "🎙️ Audio backchannel stream started (%s, PT=%d, SSRC=%d, path=%s)", source, pkt.PayloadType, pkt.SSRC, st.pathName)
		} else if cnt%50 == 0 {
			logger.Debug("RTSP", "🎙️ Forwarding audio backchannel (%s) packet #%d (PT=%d, SSRC=%d, Seq=%d, Payload=%d bytes, path=%s)",
				source, cnt, pkt.PayloadType, pkt.SSRC, pkt.SequenceNumber, len(pkt.Payload), st.pathName)
		} else {
			logger.Trace("RTSP", "🎙️ Audio backchannel (%s) packet #%d (PT=%d, SSRC=%d, Seq=%d, Payload=%d bytes, path=%s)",
				source, cnt, pkt.PayloadType, pkt.SSRC, pkt.SequenceNumber, len(pkt.Payload), st.pathName)
		}

		st.mu.RLock()
		handler := st.audioBackchannelHandler
		st.mu.RUnlock()

		if handler != nil {
			_ = handler(pkt)
		}
	}
}

// ResolveVideoCodec warms on-demand camera streams once when out-of-band video
// parameters have not yet been learned (for example when Scrypted queries ONVIF
// GetProfiles on cold boot before opening RTSP) and returns the active codec ("h264" or "h265").
func (st *Stream) ResolveVideoCodec() string {
	if !st.HasVideoParameters() {
		st.runOnDescribe()
	}
	return st.VideoCodec()
}

// LatestKeyframeAnnexB decodes the most recently received keyframe access unit
// into an Annex-B elementary stream (prefixed with parameter sets when known)
// so snapshot callers can render a live JPEG without disturbing active viewers.
func (st *Stream) LatestKeyframeAnnexB() (codec string, annexB []byte, capturedAt time.Time, ok bool) {
	st.mu.RLock()
	vpsFallback := bytes.Clone(st.h265VPS)
	spsFallback := bytes.Clone(st.h264SPS)
	ppsFallback := bytes.Clone(st.h264PPS)
	if st.videoCodec == VideoCodecH265 {
		spsFallback = bytes.Clone(st.h265SPS)
		ppsFallback = bytes.Clone(st.h265PPS)
	}
	st.mu.RUnlock()

	st.video.mu.Lock()
	codec = st.video.codec
	capturedAt = st.video.snapAt
	pkts := append([]*rtp.Packet(nil), st.video.snapPkts...)
	vps := bytes.Clone(st.video.vps)
	sps := bytes.Clone(st.video.sps)
	pps := bytes.Clone(st.video.pps)
	st.video.mu.Unlock()

	if len(pkts) == 0 {
		return "", nil, time.Time{}, false
	}
	if len(vps) == 0 {
		vps = vpsFallback
	}
	if len(sps) == 0 {
		sps = spsFallback
	}
	if len(pps) == 0 {
		pps = ppsFallback
	}

	var out bytes.Buffer
	writeNALU := func(nalu []byte) {
		if len(nalu) == 0 {
			return
		}
		out.Write([]byte{0x00, 0x00, 0x00, 0x01})
		out.Write(nalu)
	}

	if codec == VideoCodecH265 {
		dec := &rtph265.Decoder{}
		if err := dec.Init(); err != nil {
			return "", nil, time.Time{}, false
		}
		hasParams := len(vps) > 0 && len(sps) > 0 && len(pps) > 0
		if hasParams {
			writeNALU(vps)
			writeNALU(sps)
			writeNALU(pps)
		}
		wroteSlice := false
		for _, pkt := range pkts {
			nalus, err := dec.Decode(pkt)
			if err != nil {
				continue
			}
			for _, nalu := range nalus {
				if len(nalu) < 2 {
					continue
				}
				typ := (nalu[0] >> 1) & 0x3F
				if hasParams && (typ == 32 || typ == 33 || typ == 34) {
					continue
				}
				if typ <= 31 {
					wroteSlice = true
				}
				writeNALU(nalu)
			}
		}
		if !wroteSlice {
			return "", nil, time.Time{}, false
		}
		return VideoCodecH265, out.Bytes(), capturedAt, true
	}

	dec := &rtph264.Decoder{PacketizationMode: 1}
	if err := dec.Init(); err != nil {
		return "", nil, time.Time{}, false
	}
	hasParams := len(sps) > 0 && len(pps) > 0
	if hasParams {
		writeNALU(sps)
		writeNALU(pps)
	}
	wroteSlice := false
	for _, pkt := range pkts {
		nalus, err := dec.Decode(pkt)
		if err != nil {
			continue
		}
		for _, nalu := range nalus {
			if len(nalu) == 0 {
				continue
			}
			typ := nalu[0] & 0x1F
			if hasParams && (typ == 7 || typ == 8) {
				continue
			}
			if typ >= 1 && typ <= 5 {
				wroteSlice = true
			}
			writeNALU(nalu)
		}
	}
	if !wroteSlice {
		return "", nil, time.Time{}, false
	}
	return VideoCodecH264, out.Bytes(), capturedAt, true
}
