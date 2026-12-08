package onvif

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/Afrouper/steinel-cam-bridge/pkg/events"
	"github.com/Afrouper/steinel-cam-bridge/pkg/logger"
)

type MediaHandler struct {
	rtspPort      int
	rtspPath      string
	audioCodec    string
	onvifPort     int
	changeResFunc func(res string) error
	eventBus      *events.Bus

	channelsMu sync.RWMutex
	channels   []CameraChannel
}

func NewMediaHandler(rtspPort int, rtspPath string, audioCodec string, onvifPort int, changeResFunc func(res string) error, eventBus *events.Bus) *MediaHandler {
	audioCodec = strings.ToLower(strings.TrimSpace(audioCodec))
	if audioCodec == "" {
		audioCodec = "aac"
	}
	if eventBus == nil {
		eventBus = events.GlobalBus
	}
	h := &MediaHandler{
		rtspPort:      rtspPort,
		rtspPath:      rtspPath,
		audioCodec:    audioCodec,
		onvifPort:     onvifPort,
		changeResFunc: changeResFunc,
		eventBus:      eventBus,
	}
	h.channels = []CameraChannel{
		{
			Index:         1,
			Name:          "MainStream",
			Path:          rtspPath,
			AudioCodec:    audioCodec,
			Resolution:    "1080p",
			ChangeResFunc: changeResFunc,
			EventBus:      eventBus,
		},
	}
	return h
}

func (h *MediaHandler) SetChannels(channels []CameraChannel) {
	h.channelsMu.Lock()
	defer h.channelsMu.Unlock()
	h.channels = make([]CameraChannel, len(channels))
	copy(h.channels, channels)
}

func (h *MediaHandler) AddChannel(ch CameraChannel) {
	h.channelsMu.Lock()
	defer h.channelsMu.Unlock()
	h.channels = append(h.channels, ch)
}

func cloneChannelsWithCodec(src []CameraChannel) []CameraChannel {
	result := make([]CameraChannel, len(src))
	copy(result, src)
	for i := range result {
		result[i].VideoCodec = resolveChannelVideoCodec(&result[i])
	}
	return result
}

func (h *MediaHandler) Channels() []CameraChannel {
	h.channelsMu.RLock()
	defer h.channelsMu.RUnlock()
	return cloneChannelsWithCodec(h.channels)
}

var (
	xmlTagRegexCache   = make(map[string]*regexp.Regexp)
	xmlTagRegexCacheMu sync.RWMutex
)

func getXMLTagRegex(tag string) *regexp.Regexp {
	xmlTagRegexCacheMu.RLock()
	re, ok := xmlTagRegexCache[tag]
	xmlTagRegexCacheMu.RUnlock()
	if ok {
		return re
	}

	xmlTagRegexCacheMu.Lock()
	defer xmlTagRegexCacheMu.Unlock()
	if re, ok = xmlTagRegexCache[tag]; ok {
		return re
	}

	// Matches:
	// <tag>content</tag>
	// <prefix:tag>content</prefix:tag>
	// <tag attr="val">content</tag>
	// <prefix:tag attr="val">content</prefix:tag>
	pattern := fmt.Sprintf(`(?i)<(?:[a-zA-Z0-9_\-]+:)?%s(?:\s+[^>]*?)?>([^<]+)</(?:[a-zA-Z0-9_\-]+:)?%s>`, tag, tag)
	re = regexp.MustCompile(pattern)
	xmlTagRegexCache[tag] = re
	return re
}

func extractXMLTag(xmlStr, tag string) string {
	re := getXMLTagRegex(tag)
	if match := re.FindStringSubmatch(xmlStr); len(match) > 1 {
		return strings.TrimSpace(match[1])
	}

	// Fallback to checking attributes e.g. token="..." or ProfileToken="..." or Value="..."
	if val := extractXMLAttr(xmlStr, tag, "token"); val != "" {
		return strings.TrimSpace(val)
	}
	if val := extractXMLAttr(xmlStr, tag, "Value"); val != "" {
		return strings.TrimSpace(val)
	}
	if val := extractXMLAttr(xmlStr, tag, tag); val != "" {
		return strings.TrimSpace(val)
	}
	return ""
}

func extractXMLAttr(xmlStr, tag, attr string) string {
	re := getXMLAttrRegex(tag, attr)
	if match := re.FindStringSubmatch(xmlStr); len(match) > 1 {
		return strings.TrimSpace(match[1])
	}
	return ""
}

func getXMLAttrRegex(tag, attr string) *regexp.Regexp {
	key := tag + "\x00" + attr
	xmlTagRegexCacheMu.RLock()
	re, ok := xmlTagRegexCache[key]
	xmlTagRegexCacheMu.RUnlock()
	if ok {
		return re
	}

	xmlTagRegexCacheMu.Lock()
	defer xmlTagRegexCacheMu.Unlock()
	if re, ok = xmlTagRegexCache[key]; ok {
		return re
	}
	pattern := fmt.Sprintf(`(?i)<(?:[a-zA-Z0-9_\-]+:)?%s(?:\s+[^>]*?)?\s+%s\s*=\s*"([^"]+)"`, tag, attr)
	re = regexp.MustCompile(pattern)
	xmlTagRegexCache[key] = re
	return re
}

func (h *MediaHandler) Handle(action string, reqXML string, host string) (string, error) {
	op := extractSOAPOperation(reqXML)
	if op == "" {
		op = extractActionName(action)
	}

	switch op {
	case "GetServiceCapabilities":
		return h.getServiceCapabilities(), nil
	case "GetProfiles":
		return h.getProfiles(), nil
	case "GetProfile":
		return h.getProfile(reqXML), nil
	case "GetStreamUri":
		return h.getStreamUri(host, reqXML), nil
	case "GetSnapshotUri":
		return h.getSnapshotUri(host, reqXML), nil
	case "GetVideoSources":
		return h.getVideoSources(), nil
	case "GetVideoSourceConfigurations", "GetVideoSourceConfiguration":
		return h.getVideoSourceConfigurations(), nil
	case "GetVideoEncoderConfigurationOptions":
		return h.getVideoEncoderConfigurationOptions(reqXML), nil
	case "GetVideoEncoderConfigurations":
		return h.getVideoEncoderConfigurations(), nil
	case "GetVideoEncoderConfiguration":
		return h.getVideoEncoderConfiguration(reqXML), nil
	case "SetVideoEncoderConfiguration":
		return h.setVideoEncoderConfiguration(reqXML), nil
	case "GetAudioSources":
		return h.getAudioSources(), nil
	case "GetAudioSourceConfigurations", "GetAudioSourceConfiguration":
		return h.getAudioSourceConfigurations(), nil
	case "GetAudioEncoderConfigurationOptions":
		return h.getAudioEncoderConfigurationOptions(), nil
	case "GetAudioEncoderConfigurations":
		return h.getAudioEncoderConfigurations(), nil
	case "GetAudioEncoderConfiguration":
		return h.getAudioEncoderConfiguration(reqXML)
	case "SetAudioEncoderConfiguration":
		return h.setAudioEncoderConfiguration(reqXML), nil
	case "GetAudioOutputs":
		return h.getAudioOutputs(), nil
	case "GetAudioOutputConfigurations", "GetAudioOutputConfiguration":
		return h.getAudioOutputConfigurations(), nil
	case "GetOSDs":
		return h.getOSDs(reqXML), nil
	}

	// Substring fallback for bare action names when reqXML is empty (e.g. unit tests).
	switch {
	case strings.Contains(action, "GetServiceCapabilities"):
		return h.getServiceCapabilities(), nil
	case strings.Contains(action, "GetProfiles"):
		return h.getProfiles(), nil
	case strings.Contains(action, "GetProfile"):
		return h.getProfile(reqXML), nil
	case strings.Contains(action, "GetStreamUri"):
		return h.getStreamUri(host, reqXML), nil
	case strings.Contains(action, "GetSnapshotUri"):
		return h.getSnapshotUri(host, reqXML), nil
	case strings.Contains(action, "GetVideoSourceConfiguration"):
		return h.getVideoSourceConfigurations(), nil
	case strings.Contains(action, "GetAudioSourceConfiguration"):
		return h.getAudioSourceConfigurations(), nil
	case strings.Contains(action, "GetAudioOutputConfiguration"):
		return h.getAudioOutputConfigurations(), nil
	case strings.Contains(action, "GetVideoEncoderConfigurationOptions"):
		return h.getVideoEncoderConfigurationOptions(reqXML), nil
	case strings.Contains(action, "GetVideoEncoderConfigurations"):
		return h.getVideoEncoderConfigurations(), nil
	case strings.Contains(action, "GetVideoEncoderConfiguration"):
		return h.getVideoEncoderConfiguration(reqXML), nil
	case strings.Contains(action, "SetVideoEncoderConfiguration"):
		return h.setVideoEncoderConfiguration(reqXML), nil
	case strings.Contains(action, "GetAudioSources"):
		return h.getAudioSources(), nil
	case strings.Contains(action, "GetAudioOutputs"):
		return h.getAudioOutputs(), nil
	case strings.Contains(action, "GetAudioEncoderConfigurationOptions"):
		return h.getAudioEncoderConfigurationOptions(), nil
	case strings.Contains(action, "GetAudioEncoderConfigurations"):
		return h.getAudioEncoderConfigurations(), nil
	case strings.Contains(action, "GetAudioEncoderConfiguration"):
		return h.getAudioEncoderConfiguration(reqXML)
	case strings.Contains(action, "SetAudioEncoderConfiguration"):
		return h.setAudioEncoderConfiguration(reqXML), nil
	case strings.Contains(action, "GetVideoSources"):
		return h.getVideoSources(), nil
	case strings.Contains(action, "GetOSDs"):
		return h.getOSDs(reqXML), nil
	}
	return `<trt:UnknownActionResponse xmlns:trt="http://www.onvif.org/ver10/media/wsdl"/>`, nil
}

func (h *MediaHandler) getChannelResolution(ch *CameraChannel, isMain bool) (width, height int, resName string) {
	if !isMain {
		return 640, 360, "360p"
	}
	res := "1080p"
	if ch != nil {
		if ch.Resolution != "" {
			res = ch.Resolution
		}
		if ch.EventBus != nil {
			if busRes := ch.EventBus.GetStatus().Resolution; busRes != "" {
				res = busRes
			}
		}
	} else if h.eventBus != nil {
		if busRes := h.eventBus.GetStatus().Resolution; busRes != "" {
			res = busRes
		}
	}
	resLower := strings.ToLower(res)
	if strings.Contains(resLower, "720") {
		return 1280, 720, "720p"
	} else if strings.Contains(resLower, "360") {
		return 640, 360, "360p"
	}
	return 1920, 1080, "1080p"
}

const (
	videoCodecH264 = "h264"
	videoCodecH265 = "h265"
)

func normalizeVideoCodec(codec string) string {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "h265", "h.265", "hevc":
		return videoCodecH265
	default:
		return videoCodecH264
	}
}

func resolveChannelVideoCodec(ch *CameraChannel) string {
	if ch == nil {
		return videoCodecH264
	}
	if ch.VideoCodecFunc != nil {
		if codec := strings.TrimSpace(ch.VideoCodecFunc()); codec != "" {
			return normalizeVideoCodec(codec)
		}
	}
	if ch.VideoCodec != "" {
		return normalizeVideoCodec(ch.VideoCodec)
	}
	return videoCodecH264
}

func (h *MediaHandler) resolveChannelForTokens(profileToken, configToken, rawXML string) *CameraChannel {
	channels := h.Channels()
	if len(channels) == 0 {
		return nil
	}

	// Pass 1: exact token match avoids prefix collisions like "cam" vs "cam2"
	// and ensures primary legacy tokens ("Profile_Main", "VideoEncoderConfig_Main")
	// always route to channels[0] even if another camera has path "main" or "sub".
	if profileToken == "Profile_Main" || profileToken == "Profile_Sub" ||
		configToken == "VideoEncoderConfig_Main" || configToken == "VideoEncoderConfig_Sub" {
		return &channels[0]
	}
	for i := range channels {
		ch := &channels[i]
		isExactProfile := profileToken != "" &&
			(profileToken == fmt.Sprintf("Profile_%s_Main", ch.Path) ||
				profileToken == fmt.Sprintf("Profile_%s_Sub", ch.Path))
		isExactConfig := configToken != "" &&
			(configToken == fmt.Sprintf("VideoEncoderConfig_%s_Main", ch.Path) ||
				configToken == fmt.Sprintf("VideoEncoderConfig_%s_Sub", ch.Path) ||
				configToken == fmt.Sprintf("VideoEncoderConfig_%d", ch.Index))
		if isExactProfile || isExactConfig {
			return ch
		}
	}

	// Pass 2: substring fallback on non-empty path.
	for i := range channels {
		ch := &channels[i]
		if ch.Path == "" {
			continue
		}
		if (profileToken != "" && strings.Contains(profileToken, ch.Path)) ||
			(configToken != "" && strings.Contains(configToken, ch.Path)) ||
			(profileToken == "" && configToken == "" && rawXML != "" && strings.Contains(rawXML, ch.Path)) {
			return ch
		}
	}

	return &channels[0]
}

func (h *MediaHandler) formatProfileXML(token, name string, ch *CameraChannel, isMain bool, audioCodec string) string {
	audioEncoding := "AAC"
	sampleRate := 16
	if strings.ToLower(audioCodec) == "pcmu" {
		audioEncoding = "G711"
		sampleRate = 8
	}

	width, height, resName := h.getChannelResolution(ch, isMain)
	quality, bitrate, fps := "5.0", 2048, 15
	h264Profile := "High"
	encSuffix := "Main"
	if !isMain {
		quality, bitrate, fps = "3.0", 512, 10
		h264Profile = "Baseline"
		encSuffix = "Sub"
	}
	if strings.Contains(name, "1080p") && resName != "1080p" {
		name = strings.Replace(name, "1080p", resName, 1)
	}

	videoCodec := resolveChannelVideoCodec(ch)
	videoEncoding := "H264"
	codecParamsBlock := fmt.Sprintf(`
      <tt:H264>
        <tt:GovLength>%d</tt:GovLength>
        <tt:H264Profile>%s</tt:H264Profile>
      </tt:H264>`, fps*3, h264Profile)
	if videoCodec == videoCodecH265 {
		videoEncoding = "H265"
		// ONVIF Media v10 VideoEncoderConfiguration has no <tt:H265> sequence element;
		// omitting the optional <tt:H264> block keeps <tt:Multicast> and <tt:SessionTimeout> schema-valid.
		codecParamsBlock = ""
	}

	chIndex := 1
	path := h.rtspPath
	if ch != nil {
		chIndex = ch.Index
		path = ch.Path
	}

	encToken := fmt.Sprintf("VideoEncoderConfig_%s", encSuffix)
	if chIndex > 1 {
		encToken = fmt.Sprintf("VideoEncoderConfig_%s_%s", path, encSuffix)
	}

	profile := fmt.Sprintf(`  <trt:Profiles token="%s" fixed="true">
    <tt:Name>%s</tt:Name>
    <tt:VideoSourceConfiguration token="VideoSourceConfig_%d">
      <tt:Name>VideoSourceConfig_%d</tt:Name>
      <tt:UseCount>2</tt:UseCount>
      <tt:SourceToken>VideoSource_%d</tt:SourceToken>
      <tt:Bounds x="0" y="0" width="%d" height="%d"/>
    </tt:VideoSourceConfiguration>
    <tt:AudioSourceConfiguration token="AudioSourceConfig_%d">
      <tt:Name>AudioSourceConfig_%d</tt:Name>
      <tt:UseCount>2</tt:UseCount>
      <tt:SourceToken>AudioSource_%d</tt:SourceToken>
    </tt:AudioSourceConfiguration>
    <tt:VideoEncoderConfiguration token="%s">
      <tt:Name>%s</tt:Name>
      <tt:UseCount>1</tt:UseCount>
      <tt:Encoding>%s</tt:Encoding>
      <tt:Resolution>
        <tt:Width>%d</tt:Width>
        <tt:Height>%d</tt:Height>
      </tt:Resolution>
      <tt:Quality>%s</tt:Quality>
      <tt:RateControl>
        <tt:FrameRateLimit>%d</tt:FrameRateLimit>
        <tt:EncodingInterval>1</tt:EncodingInterval>
        <tt:BitrateLimit>%d</tt:BitrateLimit>
      </tt:RateControl>%s
      <tt:Multicast>
        <tt:Address><tt:Type>IPv4</tt:Type><tt:IPv4Address>0.0.0.0</tt:IPv4Address></tt:Address>
        <tt:Port>0</tt:Port>
        <tt:TTL>1</tt:TTL>
        <tt:AutoStart>false</tt:AutoStart>
      </tt:Multicast>
      <tt:SessionTimeout>PT60S</tt:SessionTimeout>
    </tt:VideoEncoderConfiguration>
    <tt:AudioEncoderConfiguration token="AudioEncoderConfig_%d">
      <tt:Name>AudioEncoderConfig_%d</tt:Name>
      <tt:UseCount>2</tt:UseCount>
      <tt:Encoding>%s</tt:Encoding>
      <tt:Bitrate>64</tt:Bitrate>
      <tt:SampleRate>%d</tt:SampleRate>
      <tt:SessionTimeout>PT60S</tt:SessionTimeout>
    </tt:AudioEncoderConfiguration>
    <tt:AudioOutputConfiguration token="AudioOutputConfig_%d">
      <tt:Name>AudioOutputConfig_%d</tt:Name>
      <tt:UseCount>1</tt:UseCount>
      <tt:OutputToken>AudioOutput_%d</tt:OutputToken>
      <tt:SendPrimacy>www.onvif.org/ver20/HalfDuplex/Server</tt:SendPrimacy>
      <tt:OutputLevel>80</tt:OutputLevel>
    </tt:AudioOutputConfiguration>
  </trt:Profiles>`,
		token, name,
		chIndex, chIndex, chIndex, width, height,
		chIndex, chIndex, chIndex,
		encToken, encToken, videoEncoding,
		width, height, quality, fps, bitrate,
		codecParamsBlock,
		chIndex, chIndex, audioEncoding, sampleRate,
		chIndex, chIndex, chIndex)

	if isAudioDisabled(audioCodec) {
		profile = audioConfigBlocks.ReplaceAllString(profile, "")
	}
	return profile
}

// audioConfigBlocks matches the audio source / encoder / output sections of a media profile.
var audioConfigBlocks = regexp.MustCompile(`(?s)\s*<tt:Audio(Source|Encoder|Output)Configuration .*?</tt:Audio(Source|Encoder|Output)Configuration>`)

// isAudioDisabled reports whether the camera's stream is published without audio.
func isAudioDisabled(audioCodec string) bool {
	switch strings.ToLower(strings.TrimSpace(audioCodec)) {
	case "none", "off", "aus", "disabled":
		return true
	}
	return false
}

func (h *MediaHandler) getProfiles() string {
	channels := h.Channels()
	if len(channels) <= 1 {
		codec := h.audioCodec
		var ch0 *CameraChannel
		if len(channels) == 1 {
			ch0 = &channels[0]
			if channels[0].AudioCodec != "" {
				codec = channels[0].AudioCodec
			}
		}
		pMain := h.formatProfileXML("Profile_Main", "MainStream 1080p", ch0, true, codec)
		pSub := h.formatProfileXML("Profile_Sub", "SubStream 360p", ch0, false, codec)

		return fmt.Sprintf(`<trt:GetProfilesResponse xmlns:trt="%s" xmlns:tt="%s">
%s
%s
</trt:GetProfilesResponse>`, NS_TRT, NS_TT, pMain, pSub)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, `<trt:GetProfilesResponse xmlns:trt="%s" xmlns:tt="%s">`, NS_TRT, NS_TT)
	for _, ch := range channels {
		mainToken := fmt.Sprintf("Profile_%s_Main", ch.Path)
		subToken := fmt.Sprintf("Profile_%s_Sub", ch.Path)
		mainName := fmt.Sprintf("%s MainStream 1080p", ch.Name)
		subName := fmt.Sprintf("%s SubStream 360p", ch.Name)

		sb.WriteString("\n")
		sb.WriteString(h.formatProfileXML(mainToken, mainName, &ch, true, ch.AudioCodec))
		sb.WriteString("\n")
		sb.WriteString(h.formatProfileXML(subToken, subName, &ch, false, ch.AudioCodec))
	}
	sb.WriteString("\n</trt:GetProfilesResponse>")
	return sb.String()
}

func (h *MediaHandler) formatSingleProfileXML(token, name string, ch *CameraChannel, isMain bool, audioCodec string) string {
	p := h.formatProfileXML(token, name, ch, isMain, audioCodec)
	p = strings.Replace(p, "<trt:Profiles ", "<trt:Profile ", 1)
	p = strings.Replace(p, "</trt:Profiles>", "</trt:Profile>", 1)
	return p
}

func (h *MediaHandler) getProfile(reqXML string) string {
	channels := h.Channels()
	reqToken := extractXMLTag(reqXML, "ProfileToken")

	if len(channels) <= 1 {
		codec := h.audioCodec
		var ch0 *CameraChannel
		if len(channels) == 1 {
			ch0 = &channels[0]
			if channels[0].AudioCodec != "" {
				codec = channels[0].AudioCodec
			}
		}
		isMain := !strings.Contains(reqToken, "Sub")
		token := "Profile_Main"
		name := "MainStream 1080p"
		if !isMain {
			token = "Profile_Sub"
			name = "SubStream 360p"
		}
		pXML := h.formatSingleProfileXML(token, name, ch0, isMain, codec)
		return fmt.Sprintf(`<trt:GetProfileResponse xmlns:trt="%s" xmlns:tt="%s">
%s
</trt:GetProfileResponse>`, NS_TRT, NS_TT, pXML)
	}

	isMain := !strings.Contains(reqToken, "Sub")
	targetCh := h.resolveChannelForTokens(reqToken, "", reqXML)

	token := fmt.Sprintf("Profile_%s_Main", targetCh.Path)
	name := fmt.Sprintf("%s MainStream 1080p", targetCh.Name)
	if !isMain {
		token = fmt.Sprintf("Profile_%s_Sub", targetCh.Path)
		name = fmt.Sprintf("%s SubStream 360p", targetCh.Name)
	}

	pXML := h.formatSingleProfileXML(token, name, targetCh, isMain, targetCh.AudioCodec)
	return fmt.Sprintf(`<trt:GetProfileResponse xmlns:trt="%s" xmlns:tt="%s">
%s
</trt:GetProfileResponse>`, NS_TRT, NS_TT, pXML)
}

func (h *MediaHandler) getStreamUri(host string, reqXML string) string {
	ip := extractHostIP(host)
	reqToken := extractXMLTag(reqXML, "ProfileToken")

	selectedPath := h.rtspPath
	if ch := h.resolveChannelForTokens(reqToken, "", reqXML); ch != nil {
		selectedPath = ch.Path
	}

	rtspURL := fmt.Sprintf("rtsp://%s:%d/%s", ip, h.rtspPort, selectedPath)
	logger.Info("ONVIF", "📹 GetStreamUri for profile '%s' -> %s", reqToken, rtspURL)

	return fmt.Sprintf(`<trt:GetStreamUriResponse xmlns:trt="%s" xmlns:tt="%s">
  <trt:MediaUri>
    <tt:Uri>%s</tt:Uri>
    <tt:InvalidAfterConnect>false</tt:InvalidAfterConnect>
    <tt:InvalidAfterReboot>false</tt:InvalidAfterReboot>
    <tt:Timeout>PT60S</tt:Timeout>
  </trt:MediaUri>
</trt:GetStreamUriResponse>`, NS_TRT, NS_TT, rtspURL)
}

func (h *MediaHandler) getSnapshotUri(host string, reqXML string) string {
	ip := extractHostIP(host)
	reqToken := extractXMLTag(reqXML, "ProfileToken")

	selectedPath := h.rtspPath
	if ch := h.resolveChannelForTokens(reqToken, "", reqXML); ch != nil {
		selectedPath = ch.Path
	}

	snapshotURL := fmt.Sprintf("http://%s:%d/api/sdcard/events/latest/snapshot.jpg?camera=%s", ip, h.onvifPort, selectedPath)
	logger.Info("ONVIF", "📸 GetSnapshotUri for profile '%s' -> %s", reqToken, snapshotURL)

	return fmt.Sprintf(`<trt:GetSnapshotUriResponse xmlns:trt="%s" xmlns:tt="%s">
  <trt:MediaUri>
    <tt:Uri>%s</tt:Uri>
    <tt:InvalidAfterConnect>false</tt:InvalidAfterConnect>
    <tt:InvalidAfterReboot>false</tt:InvalidAfterReboot>
    <tt:Timeout>PT60S</tt:Timeout>
  </trt:MediaUri>
</trt:GetSnapshotUriResponse>`, NS_TRT, NS_TT, snapshotURL)
}

func (h *MediaHandler) getVideoEncoderConfigurationOptions(reqXML string) string {
	profileToken := extractXMLTag(reqXML, "ProfileToken")
	configToken := extractXMLTag(reqXML, "ConfigurationToken")
	targetCh := h.resolveChannelForTokens(profileToken, configToken, reqXML)

	// Always retain <tt:H264> options even when the active camera stream is H.265:
	// ONVIF Media v10 clients such as Scrypted (@scrypted/onvif) read resolutionsAvailable,
	// frameRateRange, and govLengthRange from options.H264 during codec autoconfiguration.
	const commonRangesXML = `      <tt:ResolutionsAvailable><tt:Width>1920</tt:Width><tt:Height>1080</tt:Height></tt:ResolutionsAvailable>
      <tt:ResolutionsAvailable><tt:Width>1280</tt:Width><tt:Height>720</tt:Height></tt:ResolutionsAvailable>
      <tt:ResolutionsAvailable><tt:Width>640</tt:Width><tt:Height>360</tt:Height></tt:ResolutionsAvailable>
      <tt:GovLengthRange><tt:Min>15</tt:Min><tt:Max>60</tt:Max></tt:GovLengthRange>
      <tt:FrameRateRange><tt:Min>1</tt:Min><tt:Max>15</tt:Max></tt:FrameRateRange>`

	h265Block := ""
	if resolveChannelVideoCodec(targetCh) == videoCodecH265 {
		h265Block = fmt.Sprintf(`
    <tt:H265>
%s
      <tt:H265ProfilesSupported>Main</tt:H265ProfilesSupported>
    </tt:H265>`, commonRangesXML)
	}

	return fmt.Sprintf(`<trt:GetVideoEncoderConfigurationOptionsResponse xmlns:trt="%s" xmlns:tt="%s">
  <trt:Options>
    <tt:QualityRange><tt:Min>1</tt:Min><tt:Max>5</tt:Max></tt:QualityRange>
    <tt:H264>
%s
      <tt:H264ProfilesSupported>High</tt:H264ProfilesSupported>
      <tt:H264ProfilesSupported>Main</tt:H264ProfilesSupported>
      <tt:H264ProfilesSupported>Baseline</tt:H264ProfilesSupported>
    </tt:H264>%s
  </trt:Options>
</trt:GetVideoEncoderConfigurationOptionsResponse>`, NS_TRT, NS_TT, commonRangesXML, h265Block)
}

var xmlWidthTagRe = regexp.MustCompile(`<(?:[a-zA-Z0-9_\-]+:)?Width>\s*(\d+)\s*</(?:[a-zA-Z0-9_\-]+:)?Width>`)

func (h *MediaHandler) setVideoEncoderConfiguration(reqXML string) string {
	targetRes := "1080p"
	if m := xmlWidthTagRe.FindStringSubmatch(reqXML); len(m) == 2 {
		switch m[1] {
		case "1280", "720":
			targetRes = "720p"
		case "640", "360", "704":
			targetRes = "360p"
		}
	}

	token := extractXMLAttr(reqXML, "Configuration", "token")
	if isSubProfileOrConfigToken(token) {
		// Dedicated sub-stream profiles (Profile_Sub / VideoEncoderConfig_Sub) are already
		// fixed at 360p. Acknowledge without overwriting the camera's Main stream resolution
		// (prevents Scrypted's autoconfigureCodecs pass on Profile_Sub from clobbering 1080p).
		logger.Debug("ONVIF", "ℹ️ Received SetVideoEncoderConfiguration for sub-stream token '%s' (%s) -> keeping main stream resolution intact", token, targetRes)
		return fmt.Sprintf(`<trt:SetVideoEncoderConfigurationResponse xmlns:trt="%s"/>`, NS_TRT)
	}
	logger.Info("ONVIF", "🔄 Received SetVideoEncoderConfiguration -> applying %s (token: %s)", targetRes, token)

	targetCh := h.resolveChannelForTokens("", token, reqXML)

	if targetCh != nil {
		if targetCh.ChangeResFunc != nil {
			_ = targetCh.ChangeResFunc(targetRes)
		}
		if targetCh.EventBus != nil {
			targetCh.EventBus.UpdateStatusFunc(func(st *events.DeviceStatus) {
				st.Resolution = targetRes
			})
		}
	} else {
		if h.changeResFunc != nil {
			_ = h.changeResFunc(targetRes)
		}
		if h.eventBus != nil {
			h.eventBus.UpdateStatusFunc(func(st *events.DeviceStatus) {
				st.Resolution = targetRes
			})
		}
	}

	return fmt.Sprintf(`<trt:SetVideoEncoderConfigurationResponse xmlns:trt="%s"/>`, NS_TRT)
}

func (h *MediaHandler) getAudioSources() string {
	channels := h.Channels()
	if len(channels) <= 1 {
		return fmt.Sprintf(`<trt:GetAudioSourcesResponse xmlns:trt="%s" xmlns:tt="%s">
  <trt:AudioSources token="AudioSource_1">
    <tt:Channels>1</tt:Channels>
  </trt:AudioSources>
</trt:GetAudioSourcesResponse>`, NS_TRT, NS_TT)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, `<trt:GetAudioSourcesResponse xmlns:trt="%s" xmlns:tt="%s">`, NS_TRT, NS_TT)
	for _, ch := range channels {
		fmt.Fprintf(&sb, `
  <trt:AudioSources token="AudioSource_%d">
    <tt:Channels>1</tt:Channels>
  </trt:AudioSources>`, ch.Index)
	}
	sb.WriteString("\n</trt:GetAudioSourcesResponse>")
	return sb.String()
}

func (h *MediaHandler) getAudioOutputs() string {
	channels := h.Channels()
	if len(channels) <= 1 {
		return fmt.Sprintf(`<trt:GetAudioOutputsResponse xmlns:trt="%s" xmlns:tt="%s">
  <trt:AudioOutputs token="AudioOutput_1"/>
</trt:GetAudioOutputsResponse>`, NS_TRT, NS_TT)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, `<trt:GetAudioOutputsResponse xmlns:trt="%s" xmlns:tt="%s">`, NS_TRT, NS_TT)
	for _, ch := range channels {
		fmt.Fprintf(&sb, `
  <trt:AudioOutputs token="AudioOutput_%d"/>`, ch.Index)
	}
	sb.WriteString("\n</trt:GetAudioOutputsResponse>")
	return sb.String()
}

func (h *MediaHandler) getAudioEncoderConfigurationOptions() string {
	return fmt.Sprintf(`<trt:GetAudioEncoderConfigurationOptionsResponse xmlns:trt="%s" xmlns:tt="%s">
  <trt:Options>
    <tt:Options>
      <tt:Encoding>AAC</tt:Encoding>
      <tt:BitrateList><tt:Items>64</tt:Items></tt:BitrateList>
      <tt:SampleRateList><tt:Items>16</tt:Items></tt:SampleRateList>
    </tt:Options>
    <tt:Options>
      <tt:Encoding>G711</tt:Encoding>
      <tt:BitrateList><tt:Items>64</tt:Items></tt:BitrateList>
      <tt:SampleRateList><tt:Items>8</tt:Items></tt:SampleRateList>
    </tt:Options>
  </trt:Options>
</trt:GetAudioEncoderConfigurationOptionsResponse>`, NS_TRT, NS_TT)
}

func (h *MediaHandler) getVideoSources() string {
	channels := h.Channels()
	if len(channels) <= 1 {
		var ch0 *CameraChannel
		if len(channels) == 1 {
			ch0 = &channels[0]
		}
		w, hRes, _ := h.getChannelResolution(ch0, true)
		return fmt.Sprintf(`<trt:GetVideoSourcesResponse xmlns:trt="%s" xmlns:tt="%s">
  <trt:VideoSources token="VideoSource_1">
    <tt:Framerate>15.0</tt:Framerate>
    <tt:Resolution><tt:Width>%d</tt:Width><tt:Height>%d</tt:Height></tt:Resolution>
  </trt:VideoSources>
</trt:GetVideoSourcesResponse>`, NS_TRT, NS_TT, w, hRes)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, `<trt:GetVideoSourcesResponse xmlns:trt="%s" xmlns:tt="%s">`, NS_TRT, NS_TT)
	for _, ch := range channels {
		w, hRes, _ := h.getChannelResolution(&ch, true)
		fmt.Fprintf(&sb, `
  <trt:VideoSources token="VideoSource_%d">
    <tt:Framerate>15.0</tt:Framerate>
    <tt:Resolution><tt:Width>%d</tt:Width><tt:Height>%d</tt:Height></tt:Resolution>
  </trt:VideoSources>`, ch.Index, w, hRes)
	}
	sb.WriteString("\n</trt:GetVideoSourcesResponse>")
	return sb.String()
}

func (h *MediaHandler) getVideoSourceConfigurations() string {
	channels := h.Channels()
	if len(channels) <= 1 {
		var ch0 *CameraChannel
		if len(channels) == 1 {
			ch0 = &channels[0]
		}
		w, hRes, _ := h.getChannelResolution(ch0, true)
		return fmt.Sprintf(`<trt:GetVideoSourceConfigurationsResponse xmlns:trt="%s" xmlns:tt="%s">
  <trt:Configurations token="VideoSourceConfig_1">
    <tt:Name>VideoSourceConfig_1</tt:Name>
    <tt:UseCount>2</tt:UseCount>
    <tt:SourceToken>VideoSource_1</tt:SourceToken>
    <tt:Bounds x="0" y="0" width="%d" height="%d"/>
  </trt:Configurations>
</trt:GetVideoSourceConfigurationsResponse>`, NS_TRT, NS_TT, w, hRes)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, `<trt:GetVideoSourceConfigurationsResponse xmlns:trt="%s" xmlns:tt="%s">`, NS_TRT, NS_TT)
	for _, ch := range channels {
		w, hRes, _ := h.getChannelResolution(&ch, true)
		fmt.Fprintf(&sb, `
  <trt:Configurations token="VideoSourceConfig_%d">
    <tt:Name>VideoSourceConfig_%d</tt:Name>
    <tt:UseCount>2</tt:UseCount>
    <tt:SourceToken>VideoSource_%d</tt:SourceToken>
    <tt:Bounds x="0" y="0" width="%d" height="%d"/>
  </trt:Configurations>`, ch.Index, ch.Index, ch.Index, w, hRes)
	}
	sb.WriteString("\n</trt:GetVideoSourceConfigurationsResponse>")
	return sb.String()
}

func (h *MediaHandler) getAudioSourceConfigurations() string {
	channels := h.Channels()
	if len(channels) <= 1 {
		return fmt.Sprintf(`<trt:GetAudioSourceConfigurationsResponse xmlns:trt="%s" xmlns:tt="%s">
  <trt:Configurations token="AudioSourceConfig_1">
    <tt:Name>AudioSourceConfig_1</tt:Name>
    <tt:UseCount>2</tt:UseCount>
    <tt:SourceToken>AudioSource_1</tt:SourceToken>
  </trt:Configurations>
</trt:GetAudioSourceConfigurationsResponse>`, NS_TRT, NS_TT)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, `<trt:GetAudioSourceConfigurationsResponse xmlns:trt="%s" xmlns:tt="%s">`, NS_TRT, NS_TT)
	for _, ch := range channels {
		fmt.Fprintf(&sb, `
  <trt:Configurations token="AudioSourceConfig_%d">
    <tt:Name>AudioSourceConfig_%d</tt:Name>
    <tt:UseCount>2</tt:UseCount>
    <tt:SourceToken>AudioSource_%d</tt:SourceToken>
  </trt:Configurations>`, ch.Index, ch.Index, ch.Index)
	}
	sb.WriteString("\n</trt:GetAudioSourceConfigurationsResponse>")
	return sb.String()
}

func (h *MediaHandler) getAudioOutputConfigurations() string {
	channels := h.Channels()
	if len(channels) <= 1 {
		return fmt.Sprintf(`<trt:GetAudioOutputConfigurationsResponse xmlns:trt="%s" xmlns:tt="%s">
  <trt:Configurations token="AudioOutputConfig_1">
    <tt:Name>AudioOutputConfig_1</tt:Name>
    <tt:UseCount>1</tt:UseCount>
    <tt:OutputToken>AudioOutput_1</tt:OutputToken>
    <tt:SendPrimacy>www.onvif.org/ver20/HalfDuplex/Server</tt:SendPrimacy>
    <tt:OutputLevel>80</tt:OutputLevel>
  </trt:Configurations>
</trt:GetAudioOutputConfigurationsResponse>`, NS_TRT, NS_TT)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, `<trt:GetAudioOutputConfigurationsResponse xmlns:trt="%s" xmlns:tt="%s">`, NS_TRT, NS_TT)
	for _, ch := range channels {
		fmt.Fprintf(&sb, `
  <trt:Configurations token="AudioOutputConfig_%d">
    <tt:Name>AudioOutputConfig_%d</tt:Name>
    <tt:UseCount>1</tt:UseCount>
    <tt:OutputToken>AudioOutput_%d</tt:OutputToken>
    <tt:SendPrimacy>www.onvif.org/ver20/HalfDuplex/Server</tt:SendPrimacy>
    <tt:OutputLevel>80</tt:OutputLevel>
  </trt:Configurations>`, ch.Index, ch.Index, ch.Index)
	}
	sb.WriteString("\n</trt:GetAudioOutputConfigurationsResponse>")
	return sb.String()
}
