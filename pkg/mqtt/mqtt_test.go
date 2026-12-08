package mqtt

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Afrouper/steinel-cam-bridge/pkg/events"
	"github.com/Afrouper/steinel-cam-bridge/pkg/storage"
	paho "github.com/eclipse/paho.mqtt.golang"
	"github.com/stretchr/testify/assert"
)

type mockMessage struct {
	topic   string
	payload []byte
}

func (m *mockMessage) Duplicate() bool   { return false }
func (m *mockMessage) Qos() byte         { return 0 }
func (m *mockMessage) Retained() bool    { return false }
func (m *mockMessage) Topic() string     { return m.topic }
func (m *mockMessage) MessageID() uint16 { return 0 }
func (m *mockMessage) Payload() []byte   { return m.payload }
func (m *mockMessage) Ack()              {}

func TestNewClient(t *testing.T) {
	cfg := Config{
		Broker:   "tcp://127.0.0.1:1883",
		DeviceID: "de-xxxxxxx",
	}
	cb := Callbacks{}
	c := NewClient(cfg, cb, nil)

	if c.nodeID != "steinel_de_xxxxxxx" {
		t.Errorf("Expected nodeID steinel_de_xxxxxxx, got %s", c.nodeID)
	}
	if c.baseTopic != "steinel/de-xxxxxxx" {
		t.Errorf("Expected baseTopic steinel/de-xxxxxxx, got %s", c.baseTopic)
	}
}

func TestHandleHighlightCommand(t *testing.T) {
	var highlightVal int
	cb := Callbacks{
		SetHighlight: func(percent int) error {
			highlightVal = percent
			return nil
		},
	}
	c := NewClient(Config{DeviceID: "de-test"}, cb, nil)

	msg := &mockMessage{
		topic:   "steinel/de-test/highlight/set",
		payload: []byte("75"),
	}
	c.handleCommand(nil, msg)

	if highlightVal != 75 {
		t.Errorf("Expected highlight 75, got %d", highlightVal)
	}
}

func TestHandleSirenCommand(t *testing.T) {
	tests := []struct {
		name     string
		payload  string
		expected bool
	}{
		{"Plain ON", "ON", true},
		{"Plain OFF", "OFF", false},
		{"JSON ON", `{"state":"ON"}`, true},
		{"JSON OFF", `{"state":"OFF"}`, false},
		{"JSON with volume and duration", `{"state":"ON","volume_level":0.8,"duration":2}`, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var sirenVal bool
			cb := Callbacks{
				SetSiren: func(on bool) error {
					sirenVal = on
					return nil
				},
			}
			c := NewClient(Config{DeviceID: "de-test"}, cb, nil)
			msg := &mockMessage{
				topic:   "steinel/de-test/siren/set",
				payload: []byte(tc.payload),
			}
			c.handleCommand(nil, msg)

			if sirenVal != tc.expected {
				t.Errorf("Payload %q: expected siren %v, got %v", tc.payload, tc.expected, sirenVal)
			}
		})
	}
}

func TestPublishRecordingEvent(t *testing.T) {
	c := NewClient(Config{
		DeviceID:      "de-test",
		BridgeHTTPURL: "http://192.168.1.100:8000",
	}, Callbacks{}, nil)

	// Calling PublishRecordingEvent when client is nil shouldn't panic
	c.PublishRecordingEvent(storage.RecordingItem{
		ID:              "1724528700",
		StartTime:       time.Date(2026, 8, 26, 18, 0, 0, 0, time.UTC),
		EndTime:         time.Date(2026, 8, 26, 18, 0, 30, 0, time.UTC),
		DurationSeconds: 30,
		EventType:       "motion",
		FileSizeBytes:   1048576,
		ThumbnailURL:    "/api/sdcard/events/1724528700/thumbnail.jpg",
		VideoURL:        "/api/sdcard/events/1724528700/video.mp4",
	})

	// Also verify with empty ThumbnailURL (e.g. L 625 CAM SC model)
	c.PublishRecordingEvent(storage.RecordingItem{
		ID:              "1724528701",
		StartTime:       time.Date(2026, 8, 26, 18, 1, 0, 0, time.UTC),
		EndTime:         time.Date(2026, 8, 26, 18, 1, 30, 0, time.UTC),
		DurationSeconds: 30,
		EventType:       "ai_person",
		VideoURL:        "/api/sdcard/events/1724528701/video.mp4",
	})

	// Verify uninitialized/empty item is safely ignored without panic
	c.PublishRecordingEvent(storage.RecordingItem{})
	c.PublishRecordingEvent(storage.RecordingItem{ID: ""})
	c.PublishRecordingEvent(storage.RecordingItem{ID: "123", StartTime: time.Time{}})
}

func TestMultiCameraMQTT(t *testing.T) {
	var cam1LampMode string
	var cam2LampMode string

	cb1 := Callbacks{
		SetLampMode: func(mode string) error {
			cam1LampMode = mode
			return nil
		},
	}
	cb2 := Callbacks{
		SetLampMode: func(mode string) error {
			cam2LampMode = mode
			return nil
		},
	}

	c := NewClient(Config{
		TopicPrefix: "steinel",
		DeviceID:    "de-cam1",
	}, cb1, nil)

	// Register camera 2
	c.RegisterCamera(CameraDevice{
		Name:      "Garten",
		DeviceID:  "de-cam2",
		Model:     "L 620 CAM",
		Callbacks: cb2,
	})

	// Send command to Camera 1
	msg1 := &mockMessage{
		topic:   "steinel/de-cam1/light/set",
		payload: []byte("ON"),
	}
	c.handleCommand(nil, msg1)

	if cam1LampMode != "on" {
		t.Errorf("expected cam1 lamp mode 'on', got %q", cam1LampMode)
	}
	if cam2LampMode != "" {
		t.Errorf("expected cam2 lamp mode unaffected, got %q", cam2LampMode)
	}

	// Send command to Camera 2
	msg2 := &mockMessage{
		topic:   "steinel/de-cam2/light/set",
		payload: []byte("OFF"),
	}
	c.handleCommand(nil, msg2)

	if cam2LampMode != "off" {
		t.Errorf("expected cam2 lamp mode 'off', got %q", cam2LampMode)
	}
}

func TestFormatDisplayName(t *testing.T) {
	// 1. Single-camera legacy default (Name is empty) -> Steinel <Model> (<DeviceID>)
	assert.Equal(t, "Steinel L 625 CAM SC (de-xxxxxxx)", FormatDisplayName("L 625 CAM SC", "de-xxxxxxx", ""))
	assert.Equal(t, "Steinel L 620 CAM (steinel-l620)", FormatDisplayName("L 620 CAM", "steinel-l620", ""))

	// 2. Custom name without "Steinel" prefix -> "Steinel " + Name
	assert.Equal(t, "Steinel Einfahrt", FormatDisplayName("L 625 CAM SC", "de-xxxxxxx", "Einfahrt"))

	// 3. Custom name with "Steinel" prefix -> Name preserved without duplication
	assert.Equal(t, "Steinel Garten", FormatDisplayName("L 620 CAM", "steinel-l620", "Steinel Garten"))
	assert.Equal(t, "steinel terrasse", FormatDisplayName("L 620 CAM", "steinel-l620", "steinel terrasse"))
}

func TestUpdateCameraDeviceInfo_MultiCam(t *testing.T) {
	c := NewClient(Config{
		TopicPrefix: "steinel",
	}, Callbacks{}, nil)

	// Register 3 cameras with empty DeviceID (before Nabto P2P discovery)
	c.RegisterCamera(CameraDevice{
		Path:  "steinel-hinterhof",
		Name:  "Hinterhof",
		Model: "L 625 CAM SC",
	})
	c.RegisterCamera(CameraDevice{
		Path:  "steinel-einfahrt",
		Name:  "Einfahrt",
		Model: "L 625 CAM SC",
	})
	c.RegisterCamera(CameraDevice{
		Path:  "steinel-haustuer",
		Name:  "Haustür",
		Model: "L 625 CAM SC",
	})

	// Verify all 3 cameras are registered independently in the map
	c.camerasMu.RLock()
	assert.Equal(t, 3, len(c.cameras))
	cam1 := c.cameras["steinel-hinterhof"]
	cam2 := c.cameras["steinel-einfahrt"]
	cam3 := c.cameras["steinel-haustuer"]
	c.camerasMu.RUnlock()

	assert.NotNil(t, cam1)
	assert.NotNil(t, cam2)
	assert.NotNil(t, cam3)
	assert.Equal(t, "Hinterhof", cam1.Name)
	assert.Equal(t, "Einfahrt", cam2.Name)
	assert.Equal(t, "Haustür", cam3.Name)

	// Update Camera 1
	c.UpdateCameraDeviceInfo("steinel-hinterhof", "de-tq8d2vve", "pr-qtatbtbi")

	// Verify Camera 1 updated, but Camera 2 and Camera 3 remain untouched
	c.camerasMu.RLock()
	assert.Equal(t, "de-tq8d2vve", cam1.DeviceID)
	assert.Equal(t, "steinel_de_tq8d2vve", cam1.nodeID)
	assert.Equal(t, "steinel/de-tq8d2vve", cam1.baseTopic)
	assert.Equal(t, "Hinterhof", cam1.Name)

	assert.Equal(t, "", cam2.DeviceID)
	assert.Equal(t, "Einfahrt", cam2.Name)
	assert.Equal(t, "", cam3.DeviceID)
	assert.Equal(t, "Haustür", cam3.Name)
	c.camerasMu.RUnlock()

	// Update Camera 2
	c.UpdateCameraDeviceInfo("steinel-einfahrt", "de-z5f8hvyx", "pr-qtatbtbi")

	c.camerasMu.RLock()
	assert.Equal(t, "de-z5f8hvyx", cam2.DeviceID)
	assert.Equal(t, "steinel_de_z5f8hvyx", cam2.nodeID)
	assert.Equal(t, "steinel/de-z5f8hvyx", cam2.baseTopic)
	assert.Equal(t, "Einfahrt", cam2.Name)

	// Ensure Camera 1 was NOT overwritten by Camera 2
	assert.Equal(t, "de-tq8d2vve", cam1.DeviceID)
	assert.Equal(t, "steinel/de-tq8d2vve", cam1.baseTopic)
	assert.Equal(t, "Hinterhof", cam1.Name)
	c.camerasMu.RUnlock()

	// Update Camera 3
	c.UpdateCameraDeviceInfo("steinel-haustuer", "de-e3dftz9a", "pr-qtatbtbi")

	c.camerasMu.RLock()
	assert.Equal(t, "de-e3dftz9a", cam3.DeviceID)
	assert.Equal(t, "steinel_de_e3dftz9a", cam3.nodeID)
	assert.Equal(t, "steinel/de-e3dftz9a", cam3.baseTopic)
	assert.Equal(t, "Haustür", cam3.Name)

	// Check display names
	assert.Equal(t, "Steinel Hinterhof", FormatDisplayName(cam1.Model, cam1.DeviceID, cam1.Name))
	assert.Equal(t, "Steinel Einfahrt", FormatDisplayName(cam2.Model, cam2.DeviceID, cam2.Name))
	assert.Equal(t, "Steinel Haustür", FormatDisplayName(cam3.Model, cam3.DeviceID, cam3.Name))
	c.camerasMu.RUnlock()
}

func TestSingleCamera_NoDuplicateDiscovery(t *testing.T) {
	// Replicates the exact initialization in app.go for a single camera with known DeviceID
	c := NewClient(Config{
		TopicPrefix: "steinel",
		DeviceID:    "de-m4yfowbr",
	}, Callbacks{}, nil)

	// In app.go, camera 0 is registered via RegisterCamera with its path (e.g. "steinel")
	c.RegisterCamera(CameraDevice{
		Path:      "steinel",
		Name:      "",
		DeviceID:  "de-m4yfowbr",
		Model:     "L 625 CAM SC",
		Callbacks: Callbacks{SetLampMode: func(string) error { return nil }},
	})

	// Must contain exactly 1 camera, NOT 2 (prevent duplicate discovery on connect)
	c.camerasMu.RLock()
	assert.Equal(t, 1, len(c.cameras), "Expected exactly 1 camera device in map, got %d", len(c.cameras))
	cam := c.cameras["steinel"]
	c.camerasMu.RUnlock()

	assert.NotNil(t, cam)
	assert.Equal(t, "de-m4yfowbr", cam.DeviceID)
	assert.Equal(t, "steinel_de_m4yfowbr", cam.nodeID)
	assert.Equal(t, "steinel/de-m4yfowbr", cam.baseTopic)
}

type mockPahoClient struct {
	paho.Client
	mu        sync.Mutex
	published map[string]string
	retained  map[string]bool
}

func (m *mockPahoClient) IsConnected() bool { return true }
func (m *mockPahoClient) Subscribe(topic string, qos byte, callback paho.MessageHandler) paho.Token {
	return &mockToken{}
}
func (m *mockPahoClient) Unsubscribe(topics ...string) paho.Token {
	return &mockToken{}
}
func (m *mockPahoClient) Publish(topic string, qos byte, retained bool, payload interface{}) paho.Token {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.published == nil {
		m.published = make(map[string]string)
	}
	if m.retained == nil {
		m.retained = make(map[string]bool)
	}
	switch p := payload.(type) {
	case []byte:
		m.published[topic] = string(p)
	default:
		m.published[topic] = fmt.Sprint(payload)
	}
	m.retained[topic] = retained
	return &mockToken{}
}

type mockToken struct {
	paho.Token
}

func (t *mockToken) Wait() bool                       { return true }
func (t *mockToken) WaitTimeout(d time.Duration) bool { return true }
func (t *mockToken) Error() error                     { return nil }

func TestPublishDeviceStatus_LampMode(t *testing.T) {
	mockCl := &mockPahoClient{published: make(map[string]string)}
	c := NewClient(Config{
		TopicPrefix: "steinel",
		DeviceID:    "de-test",
	}, Callbacks{}, nil)
	c.client = mockCl

	dev := &CameraDevice{baseTopic: "steinel/de-test"}

	// 1. LampMode 1 (Dauerlicht) -> light/state = ON, mode/state = Dauerlicht
	mockCl.published = make(map[string]string)
	c.publishDeviceStatus(dev, events.DeviceStatus{LampMode: 1})
	assert.Equal(t, "ON", mockCl.published["steinel/de-test/light/state"])
	assert.Equal(t, "Dauerlicht", mockCl.published["steinel/de-test/mode/state"])

	// 2. LampMode 2 (Sensor Auto) -> light/state = OFF, mode/state = Sensor
	mockCl.published = make(map[string]string)
	c.publishDeviceStatus(dev, events.DeviceStatus{LampMode: 2})
	assert.Equal(t, "OFF", mockCl.published["steinel/de-test/light/state"], "Flutlicht switch in HA must be OFF when in Sensor Automatik mode")
	assert.Equal(t, "Sensor", mockCl.published["steinel/de-test/mode/state"])

	// 3. LampMode 0 (Aus) -> light/state = OFF, mode/state = Aus
	mockCl.published = make(map[string]string)
	c.publishDeviceStatus(dev, events.DeviceStatus{LampMode: 0})
	assert.Equal(t, "OFF", mockCl.published["steinel/de-test/light/state"])
	assert.Equal(t, "Aus", mockCl.published["steinel/de-test/mode/state"])
}

func TestHandleCommand_OptimisticPublishing(t *testing.T) {
	mockCl := &mockPahoClient{published: make(map[string]string)}
	c := NewClient(Config{
		TopicPrefix: "steinel",
		DeviceID:    "de-test",
	}, Callbacks{
		SetHighlight:      func(p int) error { return nil },
		SetHighlightTime:  func(s int) error { return nil },
		SetLowlight:       func(p int) error { return nil },
		SetPIRSensitivity: func(p int) error { return nil },
	}, nil)
	c.client = mockCl

	// 1. Highlight / Dimmer
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/highlight/set", payload: []byte("80")})
	assert.Equal(t, "80", mockCl.published["steinel/de-test/highlight/state"])
	assert.Equal(t, "80", mockCl.published["steinel/de-test/light/brightness/state"])

	// 2. Duration
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/duration/set", payload: []byte("120")})
	assert.Equal(t, "120", mockCl.published["steinel/de-test/duration/state"])

	// 3. Lowlight
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/lowlight/set", payload: []byte("30")})
	assert.Equal(t, "30", mockCl.published["steinel/de-test/lowlight/state"])

	// 4. PIR Sensitivity
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/pir_sensitivity/set", payload: []byte("66")})
	assert.Equal(t, "66", mockCl.published["steinel/de-test/pir_sensitivity/state"])
}

func TestHandleCommand_Reconnect(t *testing.T) {
	mockCl := &mockPahoClient{published: make(map[string]string)}
	c := NewClient(Config{
		TopicPrefix: "steinel",
		DeviceID:    "de-test",
	}, Callbacks{}, nil)
	c.client = mockCl

	reconnectCalled := false
	c.RegisterCamera(CameraDevice{
		Path: "cam1",
		Callbacks: Callbacks{
			ReconnectSession: func() error {
				reconnectCalled = true
				return nil
			},
		},
	})

	c.handleCommand(nil, &mockMessage{topic: "steinel/cam1/reconnect/set", payload: []byte("PRESS")})
	assert.True(t, reconnectCalled, "expected ReconnectSession callback to be called")
}

func TestPublishDeviceMotion_InitialAndRetained(t *testing.T) {
	mockCl := &mockPahoClient{
		published: make(map[string]string),
		retained:  make(map[string]bool),
	}
	c := NewClient(Config{
		TopicPrefix: "steinel",
		DeviceID:    "de-test",
	}, Callbacks{}, nil)
	c.client = mockCl

	dev := &CameraDevice{baseTopic: "steinel/de-test"}

	// 1. Initial / motion cleared
	c.publishDeviceMotion(dev, false)
	assert.Equal(t, "OFF", mockCl.published["steinel/de-test/motion/state"])
	assert.True(t, mockCl.retained["steinel/de-test/motion/state"], "motion/state MUST be retained")

	// 2. Motion triggered
	c.publishDeviceMotion(dev, true)
	assert.Equal(t, "ON", mockCl.published["steinel/de-test/motion/state"])
	assert.True(t, mockCl.retained["steinel/de-test/motion/state"], "motion/state MUST be retained")

	// 3. RegisterCamera publishes initial OFF
	c.RegisterCamera(CameraDevice{
		Path:     "cam2",
		DeviceID: "de-cam2",
	})
	assert.Equal(t, "OFF", mockCl.published["steinel/de-cam2/motion/state"])
	assert.True(t, mockCl.retained["steinel/de-cam2/motion/state"], "RegisterCamera must publish retained OFF for motion")
}

func TestDiscovery_Duration_Lowlight_And_Icons(t *testing.T) {
	mockCl := &mockPahoClient{published: make(map[string]string)}
	c := NewClient(Config{
		TopicPrefix: "steinel",
		DeviceID:    "de-test",
	}, Callbacks{}, nil)
	c.client = mockCl

	dev := &CameraDevice{
		nodeID:    "steinel_de_test",
		baseTopic: "steinel/de-test",
		Model:     "L 625 CAM SC",
		DeviceID:  "de-test",
	}

	c.publishDeviceDiscovery(mockCl, dev)

	// 1. Nachlaufzeit (duration)
	durTopic := "homeassistant/number/steinel_de_test/duration/config"
	assert.Contains(t, mockCl.published, durTopic, "expected discovery for number.duration")
	assert.Contains(t, mockCl.published[durTopic], `"name":"Nachlaufzeit"`)
	assert.Contains(t, mockCl.published[durTopic], `"min":5`)
	assert.Contains(t, mockCl.published[durTopic], `"max":900`)
	assert.Contains(t, mockCl.published[durTopic], `"step":5`)
	assert.Contains(t, mockCl.published[durTopic], `"unit_of_measurement":"s"`)
	assert.Contains(t, mockCl.published[durTopic], `"device_class":"duration"`)
	assert.Contains(t, mockCl.published[durTopic], `"icon":"mdi:timer-outline"`)
	assert.Contains(t, mockCl.published[durTopic], `"state_topic":"steinel/de-test/duration/state"`)
	assert.Contains(t, mockCl.published[durTopic], `"command_topic":"steinel/de-test/duration/set"`)

	// 2. Grundlicht Helligkeit (lowlight)
	lowTopic := "homeassistant/number/steinel_de_test/lowlight/config"
	assert.Contains(t, mockCl.published, lowTopic, "expected discovery for number.lowlight")
	assert.Contains(t, mockCl.published[lowTopic], `"name":"Grundlicht Helligkeit"`)
	assert.Contains(t, mockCl.published[lowTopic], `"min":0`)
	assert.Contains(t, mockCl.published[lowTopic], `"max":50`)
	assert.Contains(t, mockCl.published[lowTopic], `"step":5`)
	assert.Contains(t, mockCl.published[lowTopic], `"unit_of_measurement":"%"`)
	assert.Contains(t, mockCl.published[lowTopic], `"icon":"mdi:lightbulb-night"`)
	assert.Contains(t, mockCl.published[lowTopic], `"state_topic":"steinel/de-test/lowlight/state"`)
	assert.Contains(t, mockCl.published[lowTopic], `"command_topic":"steinel/de-test/lowlight/set"`)

	// 3. Grundlicht Dauer (lowlight_duration)
	lowDurTopic := "homeassistant/number/steinel_de_test/lowlight_duration/config"
	assert.Contains(t, mockCl.published, lowDurTopic, "expected discovery for number.lowlight_duration")
	assert.Contains(t, mockCl.published[lowDurTopic], `"name":"Grundlicht Dauer"`)
	assert.Contains(t, mockCl.published[lowDurTopic], `"min":0`)
	assert.Contains(t, mockCl.published[lowDurTopic], `"max":12`)
	assert.Contains(t, mockCl.published[lowDurTopic], `"step":1`)
	assert.Contains(t, mockCl.published[lowDurTopic], `"unit_of_measurement":"h"`)
	assert.Contains(t, mockCl.published[lowDurTopic], `"device_class":"duration"`)
	assert.Contains(t, mockCl.published[lowDurTopic], `"icon":"mdi:clock-outline"`)
	assert.Contains(t, mockCl.published[lowDurTopic], `"state_topic":"steinel/de-test/lowlight_duration/state"`)
	assert.Contains(t, mockCl.published[lowDurTopic], `"command_topic":"steinel/de-test/lowlight_duration/set"`)

	// 4. MDI Icon Korrekturen
	lightTopic := "homeassistant/light/steinel_de_test/light/config"
	assert.Contains(t, mockCl.published, lightTopic)
	assert.Contains(t, mockCl.published[lightTopic], `"icon":"mdi:light-flood-down"`, "Flutlicht icon must be mdi:light-flood-down")
	assert.NotContains(t, mockCl.published[lightTopic], "mdi:flood-light")

	reconnectTopic := "homeassistant/button/steinel_de_test/reconnect/config"
	assert.Contains(t, mockCl.published, reconnectTopic)
	assert.Contains(t, mockCl.published[reconnectTopic], `"icon":"mdi:camera-retake"`, "Reconnect icon must be mdi:camera-retake")
	assert.NotContains(t, mockCl.published[reconnectTopic], "mdi:camera-refresh")
}

func TestHandleCommand_Duration_Lowlight_LowlightDuration(t *testing.T) {
	mockCl := &mockPahoClient{published: make(map[string]string)}
	var receivedHighlightTime int
	var receivedLowlight int
	var receivedLowlightTime int

	c := NewClient(Config{
		TopicPrefix: "steinel",
		DeviceID:    "de-test",
	}, Callbacks{
		SetHighlightTime: func(s int) error { receivedHighlightTime = s; return nil },
		SetLowlight:      func(p int) error { receivedLowlight = p; return nil },
		SetLowlightTime:  func(h int) error { receivedLowlightTime = h; return nil },
	}, nil)
	c.client = mockCl

	// 1. duration/set within range
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/duration/set", payload: []byte("90")})
	assert.Equal(t, 90, receivedHighlightTime)
	assert.Equal(t, "90", mockCl.published["steinel/de-test/duration/state"])

	// 2. duration/set below min 5
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/duration/set", payload: []byte("2")})
	assert.Equal(t, 5, receivedHighlightTime)
	assert.Equal(t, "5", mockCl.published["steinel/de-test/duration/state"])

	// 3. duration/set above max 900
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/duration/set", payload: []byte("1200")})
	assert.Equal(t, 900, receivedHighlightTime)
	assert.Equal(t, "900", mockCl.published["steinel/de-test/duration/state"])

	// 4. lowlight/set within range
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/lowlight/set", payload: []byte("25")})
	assert.Equal(t, 25, receivedLowlight)
	assert.Equal(t, "25", mockCl.published["steinel/de-test/lowlight/state"])

	// 5. lowlight/set above max 50
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/lowlight/set", payload: []byte("70")})
	assert.Equal(t, 50, receivedLowlight)
	assert.Equal(t, "50", mockCl.published["steinel/de-test/lowlight/state"])

	// 6. lowlight_duration/set in hours (0..12)
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/lowlight_duration/set", payload: []byte("6")})
	assert.Equal(t, 6, receivedLowlightTime)
	assert.Equal(t, "6", mockCl.published["steinel/de-test/lowlight_duration/state"])
	assert.Equal(t, "6", mockCl.published["steinel/de-test/lowlight_time/state"])

	// 7. lowlight_duration/set above 12 hours
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/lowlight_duration/set", payload: []byte("14")})
	assert.Equal(t, 12, receivedLowlightTime)
	assert.Equal(t, "12", mockCl.published["steinel/de-test/lowlight_duration/state"])

	// 8. lowlight_time/set alias in hours
	c.handleCommand(nil, &mockMessage{topic: "steinel/de-test/lowlight_time/set", payload: []byte("4")})
	assert.Equal(t, 4, receivedLowlightTime)
	assert.Equal(t, "4", mockCl.published["steinel/de-test/lowlight_duration/state"])
	assert.Equal(t, "4", mockCl.published["steinel/de-test/lowlight_time/state"])
}

func TestPublishDeviceStatus_Duration_And_LowlightDuration(t *testing.T) {
	mockCl := &mockPahoClient{published: make(map[string]string)}
	c := NewClient(Config{
		TopicPrefix: "steinel",
		DeviceID:    "de-test",
	}, Callbacks{}, nil)
	c.client = mockCl

	dev := &CameraDevice{baseTopic: "steinel/de-test"}

	// 1. L 625 status with 90s duration, 20% lowlight, and 43200s (12h) lowlight_time
	c.publishDeviceStatus(dev, events.DeviceStatus{
		HighlightTime: 90,
		Lowlight:      20,
		LowlightTime:  43200,
	})
	assert.Equal(t, "90", mockCl.published["steinel/de-test/duration/state"])
	assert.Equal(t, "20", mockCl.published["steinel/de-test/lowlight/state"])
	assert.Equal(t, "12", mockCl.published["steinel/de-test/lowlight_duration/state"])
	assert.Equal(t, "12", mockCl.published["steinel/de-test/lowlight_time/state"])

	// 2. L 625 status with 14400s (4h) lowlight_time
	c.publishDeviceStatus(dev, events.DeviceStatus{
		LowlightTime: 14400,
	})
	assert.Equal(t, "4", mockCl.published["steinel/de-test/lowlight_duration/state"])

	// 3. L 620 status with 24*60 (1440m = all_night)
	c.publishDeviceStatus(dev, events.DeviceStatus{
		LowlightTime: 24 * 60,
	})
	assert.Equal(t, "12", mockCl.published["steinel/de-test/lowlight_duration/state"])

	// 4. L 620 status with 4*60 (240m = 4h)
	c.publishDeviceStatus(dev, events.DeviceStatus{
		LowlightTime: 4 * 60,
	})
	assert.Equal(t, "4", mockCl.published["steinel/de-test/lowlight_duration/state"])

	// 5. Status with 0 (off)
	c.publishDeviceStatus(dev, events.DeviceStatus{
		LowlightTime: 0,
	})
	assert.Equal(t, "0", mockCl.published["steinel/de-test/lowlight_duration/state"])
}

func TestLowlightTimeToHours(t *testing.T) {
	tests := []struct {
		input    int
		expected int
	}{
		{input: 0, expected: 0},
		{input: -1, expected: 0},
		// L 625 seconds (seconds / 3600)
		{input: 43200, expected: 12},
		{input: 36000, expected: 10},
		{input: 21600, expected: 6},
		{input: 14400, expected: 4},
		{input: 7200, expected: 2},
		{input: 3600, expected: 1},
		// L 620 minutes
		{input: 1440, expected: 12}, // 24*60 -> capped at 12
		{input: 720, expected: 12},  // 12*60 -> 12
		{input: 600, expected: 10},  // 10*60 -> 10
		{input: 360, expected: 6},   // 6*60 -> 6
		{input: 240, expected: 4},   // 4*60 -> 4
		{input: 120, expected: 2},   // 2*60 -> 2
		{input: 60, expected: 1},    // 1*60 -> 1
		// Direct hours
		{input: 12, expected: 12},
		{input: 8, expected: 8},
		{input: 1, expected: 1},
	}

	for _, tt := range tests {
		actual := LowlightTimeToHours(tt.input)
		assert.Equal(t, tt.expected, actual, "LowlightTimeToHours(%d)", tt.input)
	}
}

func TestMQTT_AppVersionAndConcurrentUpdate(t *testing.T) {
	mockCl := &mockPahoClient{published: make(map[string]string)}
	bus := events.NewBus()

	c := NewClient(Config{
		Broker:          "tcp://127.0.0.1:1883",
		TopicPrefix:     "steinel",
		DiscoveryPrefix: "homeassistant",
		DeviceID:        "de-init",
		AppVersion:      "v1.5.3-beta.2",
	}, Callbacks{}, bus)
	c.client = mockCl
	c.RegisterCamera(CameraDevice{
		Path:      "cam1",
		Name:      "Einfahrt",
		DeviceID:  "de-init",
		ProductID: "pr-test",
		Model:     "L 625 CAM SC",
		EventBus:  bus,
	})

	c.publishDeviceDiscovery(mockCl, c.cameras["cam1"])
	disc := mockCl.published["homeassistant/light/steinel_de_init/light/config"]
	assert.Contains(t, disc, `"sw_version":"v1.5.3-beta.2"`)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func(n int) {
			defer wg.Done()
			bus.SetMotion(n%2 == 0)
			bus.UpdateStatus(events.DeviceStatus{Highlight: 50 + n, LampMode: 1})
		}(i)
		go func(n int) {
			defer wg.Done()
			c.UpdateCameraDeviceInfo("cam1", fmt.Sprintf("de-upd-%d", n), "pr-test")
		}(i)
	}
	wg.Wait()
}

func TestPublishDeviceStatus_SirenState(t *testing.T) {
	mockCl := &mockPahoClient{published: make(map[string]string)}
	c := NewClient(Config{
		TopicPrefix: "steinel",
		DeviceID:    "de-test",
	}, Callbacks{}, nil)
	c.client = mockCl
	dev := &CameraDevice{baseTopic: "steinel/de-test"}

	// Unknown (-1 from NewBus) must not publish siren/state.
	stUnknown := events.NewBus().GetStatus()
	c.publishDeviceStatus(dev, stUnknown)
	_, ok := mockCl.published["steinel/de-test/siren/state"]
	assert.False(t, ok)

	// 0 -> OFF
	mockCl.published = make(map[string]string)
	c.publishDeviceStatus(dev, events.DeviceStatus{SirenEnabled: 0})
	assert.Equal(t, "OFF", mockCl.published["steinel/de-test/siren/state"])

	// 1 -> ON
	mockCl.published = make(map[string]string)
	c.publishDeviceStatus(dev, events.DeviceStatus{SirenEnabled: 1})
	assert.Equal(t, "ON", mockCl.published["steinel/de-test/siren/state"])
}

func TestHandleCommand_SkipsOptimisticOnError(t *testing.T) {
	mockCl := &mockPahoClient{published: make(map[string]string)}
	failErr := fmt.Errorf("camera rejected command")
	c := NewClient(Config{
		TopicPrefix: "steinel",
		DeviceID:    "de-test",
	}, Callbacks{
		SetLampMode:      func(mode string) error { return failErr },
		SetSiren:         func(on bool) error { return failErr },
		SetSpeakerVolume: func(percent int) error { return failErr },
		SetRecordMode:    func(mode int) error { return failErr },
	}, nil)
	c.client = mockCl

	cmds := []struct{ sub, payload string }{
		{"light/set", "OFF"},
		{"mode/set", "Sensor"},
		{"siren/set", "ON"},
		{"volume/set", "80"},
		{"record_mode/set", "Keine Aufnahme"},
	}
	for _, cmd := range cmds {
		c.handleCommand(nil, &mockMessage{
			topic:   "steinel/de-test/" + cmd.sub,
			payload: []byte(cmd.payload),
		})
	}

	assert.Empty(t, mockCl.published, "failed callbacks must not publish optimistic MQTT state")
}

func TestPublishRecordingEvent_MultiCameraScopedURLs(t *testing.T) {
	mockCl := &mockPahoClient{published: make(map[string]string)}
	c := NewClient(Config{
		TopicPrefix:   "steinel",
		DeviceID:      "de-cam1",
		BridgeHTTPURL: "http://192.168.1.10:8004",
	}, Callbacks{}, nil)
	c.client = mockCl

	c.RegisterCamera(CameraDevice{
		Name:     "Muelltonnen",
		DeviceID: "de-cam2",
		Path:     "steinel-muelltonnen",
	})

	c.PublishRecordingEvent(storage.RecordingItem{
		ID:              "1796020519",
		Camera:          "steinel-muelltonnen",
		StartTime:       time.Date(2026, 11, 30, 6, 38, 5, 0, time.UTC),
		EndTime:         time.Date(2026, 11, 30, 6, 38, 35, 0, time.UTC),
		DurationSeconds: 30,
		EventType:       "motion",
		FileSizeBytes:   6920601,
		ThumbnailURL:    "/api/sdcard/events/1796020519/thumbnail.jpg",
		VideoURL:        "/api/sdcard/events/1796020519/video.mp4",
	})

	raw, ok := mockCl.published["steinel/de-cam2/event/recording"]
	if !ok {
		t.Fatalf("expected published event on steinel/de-cam2/event/recording, got keys: %v", mockCl.published)
	}
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("failed to unmarshal payload: %v", err)
	}
	assert.Equal(t, "http://192.168.1.10:8004/api/cameras/steinel-muelltonnen/sdcard/events/1796020519/thumbnail.jpg", payload["thumbnail_url"])
	assert.Equal(t, "http://192.168.1.10:8004/api/cameras/steinel-muelltonnen/sdcard/events/1796020519/video.mp4", payload["video_url"])
}
