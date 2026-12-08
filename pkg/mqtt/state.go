package mqtt

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Afrouper/steinel-cam-bridge/pkg/events"
	"github.com/Afrouper/steinel-cam-bridge/pkg/logger"
	"github.com/Afrouper/steinel-cam-bridge/pkg/storage"
)

// cameraScopedURL scopes /api/sdcard/... paths under /api/cameras/<camPath>/sdcard/...
// when a camera path is known, ensuring multi-camera recording and thumbnail URLs are unambiguous.
func cameraScopedURL(baseHTTPURL, camPath, rawPath string) string {
	if camPath != "" && strings.HasPrefix(rawPath, "/api/sdcard/") {
		rawPath = "/api/cameras/" + camPath + strings.TrimPrefix(rawPath, "/api")
	}
	return fmt.Sprintf("%s%s", baseHTTPURL, rawPath)
}

// PublishRecordingEvent publishes a new recording event to Home Assistant MQTT.
func (c *Client) PublishRecordingEvent(item storage.RecordingItem) {
	if item.ID == "" || item.StartTime.IsZero() {
		logger.Debug("MQTT", "Skipping publication of uninitialized recording event")
		return
	}

	c.mu.RLock()
	cl := c.client
	targetBaseTopic := c.baseTopic
	c.mu.RUnlock()

	if cl == nil || !cl.IsConnected() {
		return
	}

	var camPath string
	if item.Camera != "" {
		c.camerasMu.RLock()
		for _, dev := range c.cameras {
			if strings.EqualFold(dev.DeviceID, item.Camera) ||
				strings.EqualFold(dev.Path, item.Camera) ||
				strings.EqualFold(dev.Name, item.Camera) ||
				strings.EqualFold(dev.nodeID, item.Camera) {
				targetBaseTopic = dev.baseTopic
				camPath = strings.Trim(dev.Path, "/")
				break
			}
		}
		c.camerasMu.RUnlock()
	}

	eventType := strings.ToLower(item.EventType)
	if eventType == "" || (eventType != "manual" && eventType != "alarm" && eventType != "record" && eventType != "plan") {
		eventType = "motion"
	}

	payload := map[string]interface{}{
		"event_type":      eventType,
		"id":              item.ID,
		"timestamp":       item.StartTime.Format(time.RFC3339),
		"duration_sec":    item.DurationSeconds,
		"file_size_bytes": item.FileSizeBytes,
		"video_url":       cameraScopedURL(c.cfg.BridgeHTTPURL, camPath, item.VideoURL),
	}
	if item.ThumbnailURL != "" {
		payload["thumbnail_url"] = cameraScopedURL(c.cfg.BridgeHTTPURL, camPath, item.ThumbnailURL)
	}

	data, err := json.Marshal(payload)
	if err == nil {
		logger.Debug("MQTT", "📢 Publishing recording event to %s/event/recording: %s", targetBaseTopic, string(data))
		// 1. Momentary event for automations (non-retained)
		tokenEvt := cl.Publish(fmt.Sprintf("%s/event/recording", targetBaseTopic), 1, false, data)
		_ = tokenEvt.WaitTimeout(2 * time.Second)

		// 2. Persistent state for dashboards and sensors (retained)
		logger.Debug("MQTT", "📢 Publishing latest recording state to %s/recording/latest: %s", targetBaseTopic, string(data))
		tokenLatest := cl.Publish(fmt.Sprintf("%s/recording/latest", targetBaseTopic), 1, true, data)
		_ = tokenLatest.WaitTimeout(2 * time.Second)
	}
}

// publishMotion publishes the binary sensor motion state (ON/OFF) for the primary device.
func (c *Client) publishMotion(isMotion bool) {
	c.mu.RLock()
	primaryDID := c.cfg.DeviceID
	baseTopic := c.baseTopic
	c.mu.RUnlock()

	var devSnapshot CameraDevice
	var found bool
	c.camerasMu.RLock()
	if dev := c.cameras[primaryDID]; dev != nil {
		devSnapshot = *dev
		found = true
	} else {
		for _, d := range c.cameras {
			if d != nil {
				devSnapshot = *d
				found = true
				break
			}
		}
	}
	c.camerasMu.RUnlock()

	if found {
		c.publishDeviceMotion(&devSnapshot, isMotion)
	} else {
		c.publishDeviceMotion(&CameraDevice{baseTopic: baseTopic}, isMotion)
	}
}

// publishDeviceMotion publishes the binary sensor motion state (ON/OFF) for a specific CameraDevice.
func (c *Client) publishDeviceMotion(dev *CameraDevice, isMotion bool) {
	c.mu.RLock()
	cl := c.client
	c.mu.RUnlock()

	if cl == nil || !cl.IsConnected() {
		return
	}

	state := "OFF"
	if isMotion {
		state = "ON"
	}
	cl.Publish(fmt.Sprintf("%s/motion/state", dev.baseTopic), 1, true, state)
}

// publishStatus publishes telemetry and device status to Home Assistant for the primary device.
func (c *Client) publishStatus(st events.DeviceStatus) {
	c.mu.RLock()
	primaryDID := c.cfg.DeviceID
	baseTopic := c.baseTopic
	c.mu.RUnlock()

	var devSnapshot CameraDevice
	var found bool
	c.camerasMu.RLock()
	if dev := c.cameras[primaryDID]; dev != nil {
		devSnapshot = *dev
		found = true
	} else {
		for _, d := range c.cameras {
			if d != nil {
				devSnapshot = *d
				found = true
				break
			}
		}
	}
	c.camerasMu.RUnlock()

	if found {
		c.publishDeviceStatus(&devSnapshot, st)
	} else {
		c.publishDeviceStatus(&CameraDevice{baseTopic: baseTopic}, st)
	}
}

// publishDeviceStatus publishes telemetry and device status for a specific CameraDevice.
func (c *Client) publishDeviceStatus(dev *CameraDevice, st events.DeviceStatus) {
	c.mu.RLock()
	cl := c.client
	c.mu.RUnlock()

	if cl == nil || !cl.IsConnected() {
		return
	}

	logger.Trace("MQTT", "Publishing device status for %s: mode=%d res=%s pir=%v lux=%d", dev.baseTopic, st.LampMode, st.Resolution, st.PIRActive, st.Lux)

	pub := func(subTopic string, val string) {
		cl.Publish(fmt.Sprintf("%s/%s", dev.baseTopic, subTopic), 1, true, val)
	}

	// 1. Lamp State & Mode
	switch st.LampMode {
	case 1:
		pub("light/state", "ON")
		pub("mode/state", "Dauerlicht")
	case 2:
		pub("light/state", "OFF")
		pub("mode/state", "Sensor")
	default:
		pub("light/state", "OFF")
		pub("mode/state", "Aus")
	}

	// 2. Brightness & Dimm values
	if st.Highlight > 0 {
		pub("highlight/state", strconv.Itoa(st.Highlight))
		pub("light/brightness/state", strconv.Itoa(st.Highlight))
	}
	pub("duration/state", strconv.Itoa(st.HighlightTime))
	pub("lowlight/state", strconv.Itoa(st.Lowlight))
	pub("lowlight_switch/state", lowlightSwitchState(st.Lowlight))
	c.rememberLowlight(dev.baseTopic, st.Lowlight)

	lowlightHours := LowlightTimeToHours(st.LowlightTime)
	pub("lowlight_duration/state", strconv.Itoa(lowlightHours))
	pub("lowlight_time/state", strconv.Itoa(lowlightHours))

	// 3. Sensor values & thresholds
	if st.Lux > 0 {
		pub("lux_threshold/state", strconv.Itoa(st.Lux))
		pub("lux/state", strconv.Itoa(st.Lux))
	}
	pub("pir_sensitivity/state", strconv.Itoa(st.PIRSensitivity))

	pirState := "OFF"
	if st.PIRActive {
		pirState = "ON"
	}
	pub("pir/state", pirState)

	// 4. Resolution
	if st.Resolution != "" {
		pub("resolution/state", st.Resolution)
	}

	// 5. Camera diagnostics, only for cameras that announce the sensors
	if dev.Callbacks.CameraInfo || dev.Callbacks.WifiSignal {
		c.publishCameraInfoState(dev.Callbacks, st, pub)
	}

	// 6. Camera-side settings and controls
	if st.SirenEnabled >= 0 {
		pub("siren/state", onOff(st.SirenEnabled))
	}
	c.publishCameraSettingsState(dev.baseTopic, st, pub)
	c.publishCameraControlsState(st, pub)
}

// LowlightTimeToHours converts model-dependent LowlightTime into hours (0-12) for Home Assistant.
// L 625 stores seconds (43200s = 12h, 7200s = 2h, etc.).
// L 620 stores minutes (1440m / 720m = 12h, 240m = 4h, etc.) or hours directly.
func LowlightTimeToHours(val int) int {
	if val <= 0 {
		return 0
	}
	if val > 720 {
		if val > 1440 {
			// L 625 seconds (e.g. 43200s -> 12h, 36000s -> 10h, etc.)
			h := (val + 1800) / 3600
			if h > 12 {
				h = 12
			}
			return h
		}
		// 1440m = 24h = all night -> 12h max on HA slider
		return 12
	}
	if val > 12 {
		// Minutes (e.g. 120m -> 2h, 240m -> 4h, etc.)
		h := (val + 30) / 60
		if h > 12 {
			h = 12
		}
		return h
	}
	// Already hours (0-12)
	return val
}
