package xiongmai

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Afrouper/steinel-cam-bridge/pkg/audio"
	"github.com/Afrouper/steinel-cam-bridge/pkg/events"
	"github.com/Afrouper/steinel-cam-bridge/pkg/rtsp"
	"github.com/pion/rtp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHeaderEncodeDecode(t *testing.T) {
	orig := &Header{
		Magic:      HeaderMagic,
		Channel:    1,
		Reserved:   [2]byte{0x00, 0x00},
		SessionID:  0x12345678,
		Sequence:   42,
		TotalPkt:   1,
		CurPkt:     0,
		MsgID:      MsgLoginReq,
		DataLength: 128,
	}

	encoded := orig.Encode()
	if len(encoded) != HeaderLength {
		t.Fatalf("expected header length %d, got %d", HeaderLength, len(encoded))
	}

	decoded, err := DecodeHeader(encoded)
	if err != nil {
		t.Fatalf("failed to decode header: %v", err)
	}

	if decoded.Magic != orig.Magic ||
		decoded.SessionID != orig.SessionID ||
		decoded.Sequence != orig.Sequence ||
		decoded.MsgID != orig.MsgID ||
		decoded.DataLength != orig.DataLength {
		t.Fatalf("decoded header mismatch: got %+v, want %+v", decoded, orig)
	}
}

func TestHashPassword(t *testing.T) {
	if got := HashPassword(""); got != "" {
		t.Errorf("empty password hash should be empty, got %q", got)
	}

	// Real-world test vector verified against Steinel iOS App packet capture
	if got := HashPassword("12345678A"); got != "EAyIB8vx" {
		t.Errorf("expected Sofia hash 'EAyIB8vx' for '12345678A', got %q", got)
	}

	pwd := "admin123"
	got := HashPassword(pwd)
	if len(got) != 8 {
		t.Errorf("expected 8-char Sofia hash, got %q (len %d)", got, len(got))
	}
}

func TestHashMD5HexAndDoubleMD5(t *testing.T) {
	if got := HashMD5Hex(""); got != "" {
		t.Errorf("empty input should return empty string, got %q", got)
	}
	if got := HashDoubleMD5Hex(""); got != "" {
		t.Errorf("empty input should return empty string, got %q", got)
	}

	// Standard lowercase 32-char hex MD5: md5("admin") = "21232f297a57a5a743894a0e4a801fc3"
	if got := HashMD5Hex("admin"); got != "21232f297a57a5a743894a0e4a801fc3" {
		t.Errorf("expected '21232f297a57a5a743894a0e4a801fc3', got %q", got)
	}

	// Double MD5: md5(md5("admin")) = md5("21232f297a57a5a743894a0e4a801fc3") = "c3284d0f94606de1fd2af172aba15bf3"
	if got := HashDoubleMD5Hex("admin"); got != "c3284d0f94606de1fd2af172aba15bf3" {
		t.Errorf("expected 'c3284d0f94606de1fd2af172aba15bf3', got %q", got)
	}
}

func TestParseMCUString(t *testing.T) {
	// Standard default string from Steinel Android App (XMDetectSettingPresenter.java)
	raw := "BubzbzfzazOU"
	cfg, err := ParseMCUString(raw)
	if err != nil {
		t.Fatalf("unexpected error parsing %q: %v", raw, err)
	}

	if cfg.Distance != 10 {
		t.Errorf("expected distance 10, got %d", cfg.Distance)
	}
	if cfg.HighlightDelaySec != 60 {
		t.Errorf("expected delay 60s, got %d", cfg.HighlightDelaySec)
	}
	// 'z' = 25 -> 25 - 25 = 0 -> LuxTable[0] = 2 Lux (night only)
	if cfg.TwilightLux != 2 {
		t.Errorf("expected min lux 2, got %d", cfg.TwilightLux)
	}
	if cfg.Highlight <= 0 {
		t.Errorf("expected positive highlight, got %d", cfg.Highlight)
	}
}

func TestMCUCommandBuilders(t *testing.T) {
	if q := BuildQueryMCUCommand(); q != "BFbU" {
		t.Errorf("expected query cmd 'BFbU', got %q", q)
	}

	// 100 Lux -> LuxTable[12] -> 25 - 12 = 13 ('n') -> "BXnU"
	if cmd := BuildSetLuxCommand(100); cmd != "BXnU" {
		t.Errorf("expected set lux cmd 'BXnU', got %q", cmd)
	}
	// 175 Lux -> LuxTable[15] -> 25 - 15 = 10 ('k') -> "BXkU"
	if cmd := BuildSetLuxCommand(175); cmd != "BXkU" {
		t.Errorf("expected set lux cmd 'BXkU', got %q", cmd)
	}

	if cmd := BuildSetLowlightCommand(20); !strings.HasPrefix(cmd, "BL") || !strings.HasSuffix(cmd, "U") {
		t.Errorf("invalid set lowlight cmd: %q", cmd)
	}

	// Maximum distance (10m) -> 20 ('u') -> "BDuU"
	if cmd := BuildSetDistanceCommand(10); cmd != "BDuU" {
		t.Errorf("expected set distance cmd 'BDuU', got %q", cmd)
	}
	// Medium distance (6m) -> 15 ('p') -> "BDpU"
	if cmd := BuildSetDistanceCommand(6); cmd != "BDpU" {
		t.Errorf("expected set distance cmd 'BDpU', got %q", cmd)
	}
	// Minimum distance (3m) -> 10 ('k') -> "BDkU"
	if cmd := BuildSetDistanceCommand(3); cmd != "BDkU" {
		t.Errorf("expected set distance cmd 'BDkU', got %q", cmd)
	}

	// 68% -> 68 / 4 = 17 ('r') -> "BHrU"
	if cmd := BuildSetHighlightCommand(68); cmd != "BHrU" {
		t.Errorf("expected set highlight cmd 'BHrU', got %q", cmd)
	}

	// 60s (1 min) -> "BTbU"
	if cmd := BuildSetHighlightDelayCommand(60); cmd != "BTbU" {
		t.Errorf("expected set delay cmd 'BTbU', got %q", cmd)
	}
}

func TestClientLoginAndAutoRTSP(t *testing.T) {
	// Start mock TCP server simulating Xiongmai port 34567
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to start mock TCP listener: %v", err)
	}
	defer func() { _ = listener.Close() }()

	port := listener.Addr().(*net.TCPAddr).Port

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		for {
			hdrBuf := make([]byte, HeaderLength)
			if _, err := io.ReadFull(conn, hdrBuf); err != nil {
				return
			}
			hdr, err := DecodeHeader(hdrBuf)
			if err != nil {
				return
			}

			payload := make([]byte, hdr.DataLength)
			if _, err := io.ReadFull(conn, payload); err != nil {
				return
			}

			var respPayload []byte
			var respMsgID uint16

			switch hdr.MsgID {
			case MsgLoginReq:
				respMsgID = MsgLoginResp
				resp := LoginResp{
					Name:      "OPUserLogin",
					Ret:       100,
					SessionID: "0x00000042",
				}
				respPayload, _ = json.Marshal(resp)

			case MsgConfigSetReq:
				respMsgID = MsgConfigSetResp
				respPayload = []byte(`{"Name":"NetWork.RTSP","Ret":100}`)

			case MsgConfigGetReq:
				respMsgID = MsgConfigGetResp
				respPayload = []byte(`{"Name":"FbExtraStateCtrl","FbExtraStateCtrl":{"ison":1}}`)

			case MsgSysManagerReq:
				respMsgID = MsgSysManagerResp
				respPayload = []byte(`{"Name":"SerialPortsInfo","SerialPortsInfo":{"SerialPortsType":0,"SerialPortsData":"BubzbzfzazOU"}}`)

			case MsgTransSendData:
				respMsgID = MsgTransSendResp
				respPayload = []byte(`{"Ret":100}`)

			default:
				respMsgID = hdr.MsgID + 1
				respPayload = []byte(`{"Ret":100}`)
			}

			respPayloadWithTerm := append(respPayload, 0x0A, 0x00)
			respHdr := Header{
				Magic:      HeaderMagic,
				Channel:    0,
				SessionID:  0x42,
				Sequence:   hdr.Sequence,
				MsgID:      respMsgID,
				DataLength: uint32(len(respPayloadWithTerm)),
			}

			_, _ = conn.Write(append(respHdr.Encode(), respPayloadWithTerm...))

			if hdr.MsgID == MsgTransSendData {
				telemetryData := []byte("BubzdzfzazOU\x0A\x00")
				tHdr := Header{
					Magic:      HeaderMagic,
					Channel:    0,
					SessionID:  0x42,
					Sequence:   hdr.Sequence + 1,
					MsgID:      MsgTransSerialData,
					DataLength: uint32(len(telemetryData)),
				}
				_, _ = conn.Write(append(tHdr.Encode(), telemetryData...))
			}
		}
	}()

	client := NewClient("127.0.0.1", port, "admin", "secret")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Connect & Login
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("failed to connect: %v", err)
	}
	defer func() { _ = client.Close() }()

	if client.sessionID != 0x42 {
		t.Errorf("expected sessionID 0x42, got 0x%08X", client.sessionID)
	}

	// Auto-RTSP Enablement
	if err := client.EnableRTSP(); err != nil {
		t.Errorf("failed to enable RTSP: %v", err)
	}

	// Light state query
	lightOn, err := client.QueryLightState()
	if err != nil {
		t.Errorf("failed to query light state: %v", err)
	}
	if !lightOn {
		t.Errorf("expected lightOn=true, got false")
	}

	// MCU Config query
	mcuCfg, err := client.QueryMCUConfig()
	if err != nil {
		t.Errorf("failed to query MCU config: %v", err)
	}
	if mcuCfg == nil || mcuCfg.Distance != 10 {
		t.Errorf("expected MCU distance 10, got %+v", mcuCfg)
	}
}

func TestTalkAudioPacketForwarding(t *testing.T) {
	// Start mock TCP server for Talk
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to start mock TCP listener: %v", err)
	}
	defer func() { _ = listener.Close() }()

	port := listener.Addr().(*net.TCPAddr).Port
	type receivedPacket struct {
		channel byte
		payload []byte
	}
	receivedAudioFrames := make(chan receivedPacket, 10)

	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func(conn net.Conn) {
				defer func() { _ = conn.Close() }()

				for {
					hdrBuf := make([]byte, HeaderLength)
					if _, rErr := io.ReadFull(conn, hdrBuf); rErr != nil {
						return
					}
					hdr, dErr := DecodeHeader(hdrBuf)
					if dErr != nil {
						return
					}

					payload := make([]byte, hdr.DataLength)
					if _, rErr := io.ReadFull(conn, payload); rErr != nil {
						return
					}

					switch hdr.MsgID {
					case MsgLoginReq:
						resp, _ := json.Marshal(LoginResp{Ret: 100, SessionID: "0x01"})
						respWithTerm := append(resp, 0x0A, 0x00)
						respHdr := Header{Magic: HeaderMagic, SessionID: 1, Sequence: hdr.Sequence, MsgID: MsgLoginResp, DataLength: uint32(len(respWithTerm))}
						_, _ = conn.Write(append(respHdr.Encode(), respWithTerm...))
					case MsgTalkClaimReq, MsgTalkClaimV2Req:
						resp := []byte(`{"Name":"OPTalk","Ret":100,"AudioFormat":{"BitRate":64,"EncodeType":"G711_ALAW","SampleBit":16,"SampleRate":8000}}`)
						respWithTerm := append(resp, 0x0A, 0x00)
						respHdr := Header{Magic: HeaderMagic, SessionID: 1, Sequence: hdr.Sequence, MsgID: hdr.MsgID + 1, DataLength: uint32(len(respWithTerm))}
						_, _ = conn.Write(append(respHdr.Encode(), respWithTerm...))
					case MsgTalkControlReq:
						resp := []byte(`{"Name":"OPTalk","Ret":100}`)
						respWithTerm := append(resp, 0x0A, 0x00)
						respHdr := Header{Magic: HeaderMagic, SessionID: 1, Sequence: hdr.Sequence, MsgID: MsgTalkControlResp, DataLength: uint32(len(respWithTerm))}
						_, _ = conn.Write(append(respHdr.Encode(), respWithTerm...))
					case MsgTalkSendData, MsgTalkAudioData:
						receivedAudioFrames <- receivedPacket{channel: hdr.Channel, payload: payload}
					default:
						resp := []byte(`{"Ret":100}`)
						respWithTerm := append(resp, 0x0A, 0x00)
						respHdr := Header{Magic: HeaderMagic, SessionID: 1, Sequence: hdr.Sequence, MsgID: hdr.MsgID + 1, DataLength: uint32(len(respWithTerm))}
						_, _ = conn.Write(append(respHdr.Encode(), respWithTerm...))
					}
				}
			}(conn)
		}
	}()

	client := NewClient("127.0.0.1", port, "admin", "")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := client.Connect(ctx); err != nil {
		t.Fatalf("failed to connect: %v", err)
	}
	defer func() { _ = client.Close() }()

	talk := NewTalkClient(client)
	defer func() { _ = talk.StopTalk() }()

	// Send an RTP G.711 Audio Packet from RTSP Backchannel (PCMU, PT=0)
	rtpPkt := &rtp.Packet{
		Header: rtp.Header{
			PayloadType:    0,
			SequenceNumber: 100,
			Timestamp:      160,
			SSRC:           0x1234,
		},
		Payload: []byte{0x55, 0x55, 0x55, 0x55, 0x55, 0x55, 0x55, 0x55},
	}

	if err := talk.SendAudioPacket(rtpPkt); err != nil {
		t.Fatalf("failed to send audio packet: %v", err)
	}

	select {
	case frame := <-receivedAudioFrames:
		expectedPCMA := audio.TranscodePCMUToPCMA(rtpPkt.Payload)
		expectedRecord := buildDVRIPTalkAudioRecord("G711_ALAW", expectedPCMA)
		assert.Equal(t, expectedRecord, frame.payload, "Audio payload must carry 8-byte 00 00 01 FA DVRIP header + PCMA samples")
		assert.Equal(t, byte(0), frame.channel, "Audio data channel must be 0 (unencrypted raw PCM audio)")
	case <-time.After(1 * time.Second):
		t.Fatalf("timeout waiting for talk audio frame on TCP socket")
	}
}

func TestSanitizeRTSPURL(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "With username and password",
			input:    "rtsp://admin:supersecret@192.168.1.100:554/stream=0",
			expected: "rtsp://admin:xxxxx@192.168.1.100:554/stream=0",
		},
		{
			name:     "With username only",
			input:    "rtsp://admin@192.168.1.100:554/stream=0",
			expected: "rtsp://admin@192.168.1.100:554/stream=0",
		},
		{
			name:     "Without auth",
			input:    "rtsp://192.168.1.100:554/stream=0",
			expected: "rtsp://192.168.1.100:554/stream=0",
		},
		{
			name:     "Steinel path format with password in query",
			input:    "rtsp://192.168.178.5:554/user=admin_password=supersecret_channel=1_stream=0.sdp?real_stream",
			expected: "rtsp://192.168.178.5:554/user=admin_password=***_channel=1_stream=0.sdp?real_stream",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeRTSPURL(tc.input)
			if got != tc.expected {
				t.Errorf("SanitizeRTSPURL(%q) = %q, want %q", tc.input, got, tc.expected)
			}
		})
	}
}

func TestClientLoginFallback(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to create listener: %v", err)
	}
	defer func() { _ = listener.Close() }()

	port := listener.Addr().(*net.TCPAddr).Port

	// Mock server that rejects Sofia hash with 124, but accepts empty password
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		for {
			hdrBuf := make([]byte, HeaderLength)
			if _, err := io.ReadFull(conn, hdrBuf); err != nil {
				return
			}
			hdr, err := DecodeHeader(hdrBuf)
			if err != nil {
				return
			}
			payload := make([]byte, hdr.DataLength)
			if _, err := io.ReadFull(conn, payload); err != nil {
				return
			}

			if hdr.MsgID == MsgLoginReq {
				var req LoginReq
				_ = json.Unmarshal(payload, &req)

				var respPayload []byte
				if req.PassWord == "" {
					// Accept empty password
					resp := LoginResp{
						Name:      "OPUserLogin",
						Ret:       100,
						SessionID: "0x00000007",
					}
					respPayload, _ = json.Marshal(resp)
				} else {
					// Reject others with 124
					resp := LoginResp{
						Name: "OPUserLogin",
						Ret:  124,
					}
					respPayload, _ = json.Marshal(resp)
				}

				respHdr := &Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0,
					Sequence:   hdr.Sequence,
					TotalPkt:   1,
					CurPkt:     0,
					MsgID:      MsgLoginResp,
					DataLength: uint32(len(respPayload)),
				}
				_, _ = conn.Write(respHdr.Encode())
				_, _ = conn.Write(respPayload)
			} else {
				respPayload := []byte(`{"Ret":100}` + "\n\x00")
				respHdr := &Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0,
					Sequence:   hdr.Sequence,
					TotalPkt:   1,
					CurPkt:     0,
					MsgID:      hdr.MsgID + 1,
					DataLength: uint32(len(respPayload)),
				}
				_, _ = conn.Write(respHdr.Encode())
				_, _ = conn.Write(respPayload)
			}
		}
	}()

	client := NewClient("127.0.0.1", port, "admin", "someWrongPassword")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := client.Connect(ctx); err != nil {
		t.Fatalf("expected fallback to succeed, got error: %v", err)
	}
	if client.sessionID != 0x07 {
		t.Fatalf("expected session ID 0x07, got 0x%08X", client.sessionID)
	}
}

func TestMaskPassword(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"", "<empty>"},
		{"a", "*"},
		{"ab", "**"},
		{"abc", "***"},
		{"abcd", "****"},
		{"secret123", "*********"},
		{"superlongpassword", "*****************"},
	}

	for _, tc := range tests {
		got := MaskPassword(tc.input)
		if got != tc.expected {
			t.Errorf("MaskPassword(%q) = %q, want %q", tc.input, got, tc.expected)
		}
	}
}

func TestGetPasswordCandidates(t *testing.T) {
	client := NewClient("192.168.1.100", 34567, "admin", "testPass123")
	candidates := client.getPasswordCandidates()

	if len(candidates) != 3 {
		t.Fatalf("expected 3 candidates for configured password, got %d", len(candidates))
	}

	foundSofiaMobile := false
	foundSofiaPlain := false
	foundPlaintext := false

	for _, cand := range candidates {
		if cand.label == "Sofia 8-char hash (LoginType: DVRIP-Mobile)" {
			foundSofiaMobile = true
			if cand.loginType != "DVRIP-Mobile" {
				t.Errorf("expected loginType 'DVRIP-Mobile', got %q", cand.loginType)
			}
			if len(cand.password) != 8 {
				t.Errorf("expected 8-char Sofia hash, got length %d", len(cand.password))
			}
		}
		if cand.label == "Sofia 8-char hash (no LoginType)" {
			foundSofiaPlain = true
			if cand.loginType != "" {
				t.Errorf("expected empty loginType, got %q", cand.loginType)
			}
		}
		if cand.label == "Plaintext password (no LoginType)" {
			foundPlaintext = true
			if cand.password != "testPass123" {
				t.Errorf("expected plaintext password 'testPass123', got %q", cand.password)
			}
		}
	}

	if !foundSofiaMobile {
		t.Error("expected Sofia 8-char hash (LoginType: DVRIP-Mobile) candidate")
	}
	if !foundSofiaPlain {
		t.Error("expected Sofia 8-char hash (no LoginType) candidate")
	}
	if !foundPlaintext {
		t.Error("expected Plaintext candidate")
	}

	// Verify unconfigured client generates exactly 1 empty password variant
	emptyClient := NewClient("192.168.1.100", 34567, "admin", "")
	emptyCandidates := emptyClient.getPasswordCandidates()
	if len(emptyCandidates) != 1 {
		t.Fatalf("expected 1 candidate for unconfigured client, got %d", len(emptyCandidates))
	}
	if emptyCandidates[0].password != "" {
		t.Errorf("expected empty password for unconfigured client, got %q", emptyCandidates[0].password)
	}
}

func TestAES128CBC(t *testing.T) {
	key := []byte(DefaultSofiaAESKey)
	plain := []byte(`{"Name":"TestPayload","Data":12345}`)

	cipherBytes, err := encryptAES128CBC(key, plain)
	if err != nil {
		t.Fatalf("encryptAES128CBC failed: %v", err)
	}
	if len(cipherBytes)%16 != 0 {
		t.Errorf("ciphertext length %d not a multiple of 16", len(cipherBytes))
	}

	decrypted, err := decryptAES128CBC(key, cipherBytes)
	if err != nil {
		t.Fatalf("decryptAES128CBC failed: %v", err)
	}

	if string(decrypted) != string(plain) {
		t.Errorf("decrypted mismatch: got %q, want %q", string(decrypted), string(plain))
	}

	// Error handling tests
	if _, err := decryptAES128CBC(key, nil); err == nil {
		t.Error("expected error for empty ciphertext")
	}
	if _, err := decryptAES128CBC(key, []byte{1, 2, 3}); err == nil {
		t.Error("expected error for unaligned ciphertext")
	}
	if _, err := encryptAES128CBC([]byte("short"), plain); err == nil {
		t.Error("expected error for invalid key size")
	}
}

func TestEncryptDecryptSessionPayload(t *testing.T) {
	c := &Client{
		communicateKey: []byte("0123456789abcdef"),
	}
	plainJSON := []byte(`{"Name":"OPMonitor","OPMonitor":{"Action":"Start","Parameter":{"Channel":0,"CombinMode":"NONE","StreamType":"Main","TransMode":"TCP"}},"SessionID":"0x000000007b"}`)

	enc, err := c.EncryptSessionPayload(plainJSON)
	if err != nil {
		t.Fatalf("EncryptSessionPayload failed: %v", err)
	}
	if len(enc) == 0 || enc[len(enc)-1] != 0x00 {
		t.Fatalf("expected trailing null byte, got len=%d", len(enc))
	}

	dec, err := c.DecryptSessionPayload(enc)
	if err != nil {
		t.Fatalf("DecryptSessionPayload failed: %v", err)
	}
	if string(dec) != string(plainJSON) {
		t.Fatalf("decrypted JSON mismatch: got %q, want %q", string(dec), string(plainJSON))
	}
}

func TestRSACrypto(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	modulusHex := strings.ToUpper(fmt.Sprintf("%X", privKey.N))
	pubKeyStr := fmt.Sprintf("%s,010001", modulusHex)

	parsedPub, err := parseRSAPublicKey(pubKeyStr)
	if err != nil {
		t.Fatalf("parseRSAPublicKey failed: %v", err)
	}
	if parsedPub.N.Cmp(privKey.N) != 0 || parsedPub.E != privKey.E {
		t.Fatal("parsed public key components do not match")
	}

	encHex, err := encryptRSAPublicKey(parsedPub, []byte("testSecret"))
	if err != nil {
		t.Fatalf("encryptRSAPublicKey failed: %v", err)
	}
	if len(encHex) != 256 {
		t.Errorf("expected 256 hex chars for 1024-bit RSA, got %d", len(encHex))
	}

	rawCipher, err := hex.DecodeString(encHex)
	if err != nil {
		t.Fatalf("hex decode failed: %v", err)
	}
	//nolint:staticcheck // Verifying RSA_V1.5 decryption in test
	plain, err := rsa.DecryptPKCS1v15(rand.Reader, privKey, rawCipher)
	if err != nil {
		t.Fatalf("RSA decryption failed: %v", err)
	}
	if string(plain) != "testSecret" {
		t.Errorf("decrypted secret mismatch: got %q, want 'testSecret'", string(plain))
	}

	// Error handling
	if _, err := parseRSAPublicKey(""); err == nil {
		t.Error("expected error for empty public key")
	}
	if _, err := parseRSAPublicKey("INVALID_HEX,010001"); err == nil {
		t.Error("expected error for invalid hex modulus")
	}
}

func TestAdaptiveRSALogin(t *testing.T) {
	// Generates an RSA key to act as the camera
	privKey, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("failed to generate test RSA key: %v", err)
	}

	modulusHex := strings.ToUpper(fmt.Sprintf("%X", privKey.N))
	pubKeyStr := fmt.Sprintf("%s,010001", modulusHex)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to start listener: %v", err)
	}
	defer func() { _ = listener.Close() }()

	port := listener.Addr().(*net.TCPAddr).Port

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		for {
			hdrBuf := make([]byte, HeaderLength)
			if _, err := io.ReadFull(conn, hdrBuf); err != nil {
				return
			}
			hdr, err := DecodeHeader(hdrBuf)
			if err != nil {
				return
			}
			payload := make([]byte, hdr.DataLength)
			if _, err := io.ReadFull(conn, payload); err != nil {
				return
			}

			switch hdr.MsgID {
			case MsgMonitorClaimReq: // 1413
				claimResp := MonitorClaimResp{
					Ret:         100,
					Bits:        1024,
					EncryptAlgo: "RSA_V1.5",
					PublicKey:   pubKeyStr,
					LoginEncryptionType: LoginEncryptionType{
						RSA:  true,
						MD5:  false,
						NONE: false,
					},
					NotEncryptMsgID: []int{1000, 1001, 1008, 1009},
				}
				claimBytes, _ := json.Marshal(claimResp)
				encClaim, _ := encryptAES128CBC([]byte(DefaultSofiaAESKey), claimBytes)
				b64Claim := base64.StdEncoding.EncodeToString(encClaim)

				respPayloadWithTerm := append([]byte(b64Claim), 0x0A, 0x00)
				respHdr := &Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  hdr.SessionID,
					Sequence:   hdr.Sequence,
					MsgID:      MsgMonitorClaimResp, // 1414
					DataLength: uint32(len(respPayloadWithTerm)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayloadWithTerm...))

			case MsgLoginReq: // 1000
				var req LoginReq
				cleanPayload := strings.TrimRight(string(payload), "\x00\r\n ")
				if strings.HasPrefix(cleanPayload, "{") {
					if err := json.Unmarshal([]byte(cleanPayload), &req); err != nil {
						return
					}
				} else {
					cipherBytes, decErr := base64.StdEncoding.DecodeString(cleanPayload)
					if decErr != nil {
						return
					}
					plainJSON, decErr := decryptAES128CBC([]byte(DefaultSofiaAESKey), cipherBytes)
					if decErr != nil {
						return
					}
					if err := json.Unmarshal(plainJSON, &req); err != nil {
						return
					}
				}

				// Validate that request uses RSA-encrypted fields and LoginType DVRIP-FutureHome or DVRIP-Xm030
				if (req.LoginType != "DVRIP-FutureHome" && req.LoginType != "DVRIP-Xm030") || req.EncryptType != "MD5" {
					return
				}

				// Decrypt username & password
				userCipher, _ := hex.DecodeString(req.UserName)
				//nolint:staticcheck // Mock server decrypting RSA_V1.5 in test
				userPlain, _ := rsa.DecryptPKCS1v15(rand.Reader, privKey, userCipher)

				pwdCipher, _ := hex.DecodeString(req.PassWord)
				//nolint:staticcheck // Mock server decrypting RSA_V1.5 in test
				pwdPlain, _ := rsa.DecryptPKCS1v15(rand.Reader, privKey, pwdCipher)

				expectedSofiaHash := HashPassword("testCameraPassword")
				if string(userPlain) != "admin" || string(pwdPlain) != expectedSofiaHash {
					resp := LoginResp{Name: "OPUserLogin", Ret: 106}
					respData, _ := json.Marshal(resp)
					respTerm := append(respData, 0x0A, 0x00)
					rHdr := Header{Magic: HeaderMagic, Channel: 1, Sequence: hdr.Sequence, MsgID: MsgLoginResp, DataLength: uint32(len(respTerm))}
					_, _ = conn.Write(append(rHdr.Encode(), respTerm...))
					continue
				}

				// Successful login response
				resp := LoginResp{
					Name:          "OPUserLogin",
					Ret:           100,
					SessionID:     "0x000000AA",
					AliveInterval: 20,
					DeviceType:    "IPC",
				}
				respData, _ := json.Marshal(resp)
				respTerm := append(respData, 0x0A, 0x00)
				rHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0xAA,
					Sequence:   hdr.Sequence,
					MsgID:      MsgLoginResp,
					DataLength: uint32(len(respTerm)),
				}
				_, _ = conn.Write(append(rHdr.Encode(), respTerm...))

			default:
				respPayloadWithTerm := []byte(`{"Ret":100}` + "\n\x00")
				respHdr := &Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  hdr.SessionID,
					Sequence:   hdr.Sequence,
					MsgID:      hdr.MsgID + 1,
					DataLength: uint32(len(respPayloadWithTerm)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayloadWithTerm...))
			}
		}
	}()

	client := NewClient("127.0.0.1", port, "admin", "testCameraPassword")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := client.Connect(ctx); err != nil {
		t.Fatalf("expected successful RSA login, got error: %v", err)
	}
	defer func() { _ = client.Close() }()

	if !client.IsLoggedIn() {
		t.Fatal("expected client to be logged in")
	}
	if client.sessionID != 0xAA {
		t.Fatalf("expected session ID 0xAA, got 0x%08X", client.sessionID)
	}
	if client.GetEffectivePassword() != HashPassword("testCameraPassword") {
		t.Fatalf("expected effective password to be Sofia hash %q, got %q",
			HashPassword("testCameraPassword"), client.GetEffectivePassword())
	}
}

func TestGenerateCommunicateKey(t *testing.T) {
	for i := 0; i < 20; i++ {
		key, err := generateCommunicateKey()
		if err != nil {
			t.Fatalf("failed to generate communicate key: %v", err)
		}
		if len(key) != 16 {
			t.Fatalf("expected length 16, got %d (key: %q)", len(key), key)
		}
		for _, ch := range key {
			isAlphaNum := (ch >= '0' && ch <= '9') || (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')
			if !isAlphaNum {
				t.Fatalf("invalid non-alphanumeric character %c in key %q", ch, key)
			}
		}
	}
}

func TestAdaptiveRSALoginCandidatesFallback(t *testing.T) {
	// Generates an RSA key to act as the camera
	privKey, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("failed to generate test RSA key: %v", err)
	}

	modulusHex := strings.ToUpper(fmt.Sprintf("%X", privKey.N))
	pubKeyStr := fmt.Sprintf("%s,010001", modulusHex)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to start listener: %v", err)
	}
	defer func() { _ = listener.Close() }()

	port := listener.Addr().(*net.TCPAddr).Port

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		for {
			hdrBuf := make([]byte, HeaderLength)
			if _, err := io.ReadFull(conn, hdrBuf); err != nil {
				return
			}
			hdr, err := DecodeHeader(hdrBuf)
			if err != nil {
				return
			}
			payload := make([]byte, hdr.DataLength)
			if _, err := io.ReadFull(conn, payload); err != nil {
				return
			}

			switch hdr.MsgID {
			case MsgMonitorClaimReq: // 1413
				claimResp := MonitorClaimResp{
					Ret:         100,
					Bits:        1024,
					EncryptAlgo: "RSA_V1.5",
					PublicKey:   pubKeyStr,
					LoginEncryptionType: LoginEncryptionType{
						RSA:  true,
						MD5:  false,
						NONE: false,
					},
					NotEncryptMsgID: []int{1000, 1001, 1008, 1009},
				}
				claimBytes, _ := json.Marshal(claimResp)
				encClaim, _ := encryptAES128CBC([]byte(DefaultSofiaAESKey), claimBytes)
				b64Claim := base64.StdEncoding.EncodeToString(encClaim)

				respPayloadWithTerm := append([]byte(b64Claim), 0x0A, 0x00)
				respHdr := &Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  hdr.SessionID,
					Sequence:   hdr.Sequence,
					MsgID:      MsgMonitorClaimResp, // 1414
					DataLength: uint32(len(respPayloadWithTerm)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayloadWithTerm...))

			case MsgLoginReq: // 1000
				var req LoginReq
				cleanPayload := strings.TrimRight(string(payload), "\x00\r\n ")
				if strings.HasPrefix(cleanPayload, "{") {
					if err := json.Unmarshal([]byte(cleanPayload), &req); err != nil {
						return
					}
				} else {
					cipherBytes, decErr := base64.StdEncoding.DecodeString(cleanPayload)
					if decErr != nil {
						return
					}
					plainJSON, decErr := decryptAES128CBC([]byte(DefaultSofiaAESKey), cipherBytes)
					if decErr != nil {
						return
					}
					if err := json.Unmarshal(plainJSON, &req); err != nil {
						return
					}
				}

				// Decrypt CommunicateKey and verify it is a 16-char alphanumeric string
				commCipher, _ := hex.DecodeString(req.CommunicateKey)
				//nolint:staticcheck // Mock server decrypting RSA_V1.5 in test
				commPlain, _ := rsa.DecryptPKCS1v15(rand.Reader, privKey, commCipher)
				if len(commPlain) != 16 {
					t.Errorf("expected 16-byte communicate key, got %d", len(commPlain))
				}

				// Decrypt password
				pwdCipher, _ := hex.DecodeString(req.PassWord)
				//nolint:staticcheck // Mock server decrypting RSA_V1.5 in test
				pwdPlain, _ := rsa.DecryptPKCS1v15(rand.Reader, privKey, pwdCipher)

				// Candidate 1: Sofia hash -> reject with Ret: 124 (LOGIN_ENC_PWD_NOT_SUP)
				if string(pwdPlain) == HashPassword("testPlainPassword") {
					resp := LoginResp{Name: "OPUserLogin", Ret: 124}
					respData, _ := json.Marshal(resp)
					respTerm := append(respData, 0x0A, 0x00)
					rHdr := Header{Magic: HeaderMagic, Channel: 1, Sequence: hdr.Sequence, MsgID: MsgLoginResp, DataLength: uint32(len(respTerm))}
					_, _ = conn.Write(append(rHdr.Encode(), respTerm...))
					continue
				}

				// Candidate 2: Plaintext password -> accept with Ret: 100
				if string(pwdPlain) == "testPlainPassword" {
					resp := LoginResp{
						Name:          "OPUserLogin",
						Ret:           100,
						SessionID:     "0x000000BB",
						AliveInterval: 20,
						DeviceType:    "IPC",
					}
					respData, _ := json.Marshal(resp)
					respTerm := append(respData, 0x0A, 0x00)
					rHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0xBB,
						Sequence:   hdr.Sequence,
						MsgID:      MsgLoginResp,
						DataLength: uint32(len(respTerm)),
					}
					_, _ = conn.Write(append(rHdr.Encode(), respTerm...))
					continue
				}

				// Unexpected
				resp := LoginResp{Name: "OPUserLogin", Ret: 106}
				respData, _ := json.Marshal(resp)
				respTerm := append(respData, 0x0A, 0x00)
				rHdr := Header{Magic: HeaderMagic, Channel: 1, Sequence: hdr.Sequence, MsgID: MsgLoginResp, DataLength: uint32(len(respTerm))}
				_, _ = conn.Write(append(rHdr.Encode(), respTerm...))

			default:
				respPayloadWithTerm := []byte(`{"Ret":100}` + "\n\x00")
				respHdr := &Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  hdr.SessionID,
					Sequence:   hdr.Sequence,
					MsgID:      hdr.MsgID + 1,
					DataLength: uint32(len(respPayloadWithTerm)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayloadWithTerm...))
			}
		}
	}()

	client := NewClient("127.0.0.1", port, "admin", "testPlainPassword")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := client.Connect(ctx); err != nil {
		t.Fatalf("expected successful RSA login with candidate fallback, got error: %v", err)
	}
	defer func() { _ = client.Close() }()

	if !client.IsLoggedIn() {
		t.Fatal("expected client to be logged in")
	}
	if client.sessionID != 0xBB {
		t.Fatalf("expected session ID 0xBB, got 0x%08X", client.sessionID)
	}
	if client.GetEffectivePassword() != "testPlainPassword" {
		t.Fatalf("expected effective password to be plaintext 'testPlainPassword', got %q",
			client.GetEffectivePassword())
	}
}

func TestFormatLoginError(t *testing.T) {
	tests := []struct {
		code     int
		contains string
	}{
		{100, "success"},
		{106, "check 'camera_password'"},
		{124, "LOGIN_ENC_PWD_NOT_SUP"},
		{125, "user does not exist"},
		{126, "locked"},
		{127, "concurrent"},
		{128, "permission denied"},
		{129, "format error"},
		{999, "rejected by camera with code 999"},
	}

	for _, tc := range tests {
		msg := formatLoginError(tc.code)
		if !strings.Contains(msg, tc.contains) {
			t.Errorf("formatLoginError(%d) = %q, want it to contain %q", tc.code, msg, tc.contains)
		}
	}
}

func TestShouldEncryptWhitelist(t *testing.T) {
	c := NewClient("127.0.0.1", 34567, "admin", "secret")
	// Initially, encryption is disabled
	if c.shouldEncrypt(MsgConfigSetReq) {
		t.Error("expected shouldEncrypt to be false when dataEncryptionAES is inactive")
	}

	// Activate encryption with 16-byte CommunicateKey
	c.communicateKey = []byte("0123456789ABCDEF")
	c.dataEncryptionAES = true
	c.initNotEncryptMsgIDs([]int{1000, 1001, 1008, 1009, 1413, 1414, 1432})

	// Whitelisted messages must NOT be encrypted
	if c.shouldEncrypt(MsgLoginReq) {
		t.Error("MsgLoginReq (1000) should not be encrypted")
	}
	if c.shouldEncrypt(MsgLoginResp) {
		t.Error("MsgLoginResp (1001) should not be encrypted")
	}
	if c.shouldEncrypt(MsgLogoutReq) {
		t.Error("MsgLogoutReq (1008) should not be encrypted")
	}
	if c.shouldEncrypt(MsgMonitorClaimReq) {
		t.Error("MsgMonitorClaimReq (1413) should not be encrypted")
	}
	if c.shouldEncrypt(MsgTalkAudioData) {
		t.Error("MsgTalkAudioData (1432) should not be encrypted")
	}

	// Non-whitelisted control messages MUST be encrypted
	if !c.shouldEncrypt(MsgConfigSetReq) {
		t.Error("MsgConfigSetReq (1040) must be encrypted")
	}
	if !c.shouldEncrypt(MsgConfigGetReq) {
		t.Error("MsgConfigGetReq (1042) must be encrypted")
	}
	if !c.shouldEncrypt(MsgSysManagerReq) {
		t.Error("MsgSysManagerReq (1020) must be encrypted")
	}
	if !c.shouldEncrypt(MsgKeepAliveReq) {
		t.Error("MsgKeepAliveReq (1006) must be encrypted")
	}
	if !c.shouldEncrypt(MsgFileSearchReq) {
		t.Error("MsgFileSearchReq (1440) must be encrypted")
	}
}

func TestEncryptedPostLoginControlMessages(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("failed to generate test RSA key: %v", err)
	}

	modulusHex := strings.ToUpper(fmt.Sprintf("%X", privKey.N))
	pubKeyStr := fmt.Sprintf("%s,010001", modulusHex)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to start listener: %v", err)
	}
	defer func() { _ = listener.Close() }()

	port := listener.Addr().(*net.TCPAddr).Port

	var capturedCommKey []byte
	receivedEncrypted1578 := make(chan bool, 1)
	receivedEncrypted1572Light := make(chan bool, 1)
	receivedEncrypted1572Query := make(chan bool, 1)
	receivedEncrypted1006 := make(chan bool, 1)

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		for {
			hdrBuf := make([]byte, HeaderLength)
			if _, err := io.ReadFull(conn, hdrBuf); err != nil {
				return
			}
			hdr, err := DecodeHeader(hdrBuf)
			if err != nil {
				return
			}
			payload := make([]byte, hdr.DataLength)
			if _, err := io.ReadFull(conn, payload); err != nil {
				return
			}

			cleanPayload := strings.TrimRight(string(payload), "\x00\r\n ")

			switch hdr.MsgID {
			case MsgMonitorClaimReq: // 1413
				claimResp := MonitorClaimResp{
					Ret:         100,
					Bits:        1024,
					EncryptAlgo: "RSA_V1.5",
					PublicKey:   pubKeyStr,
					LoginEncryptionType: LoginEncryptionType{
						RSA: true,
					},
					DataEncryptionType: map[string]bool{
						"AES":   true,
						"AESV2": true,
					},
					NotEncryptMsgID: []int{1000, 1001, 1008, 1009, 1413, 1414, 1432, 1434, 1435, 1580, 1582},
				}
				claimBytes, _ := json.Marshal(claimResp)
				encClaim, _ := encryptAES128CBC([]byte(DefaultSofiaAESKey), claimBytes)
				b64Claim := base64.StdEncoding.EncodeToString(encClaim)

				respPayloadWithTerm := append([]byte(b64Claim), 0x00)
				respHdr := &Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  hdr.SessionID,
					Sequence:   hdr.Sequence,
					MsgID:      MsgMonitorClaimResp,
					DataLength: uint32(len(respPayloadWithTerm)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayloadWithTerm...))

			case MsgLoginReq: // 1000
				var req LoginReq
				if strings.HasPrefix(cleanPayload, "{") {
					_ = json.Unmarshal([]byte(cleanPayload), &req)
				} else {
					cipherBytes, _ := base64.StdEncoding.DecodeString(cleanPayload)
					plainJSON, _ := decryptAES128CBC([]byte(DefaultSofiaAESKey), cipherBytes)
					_ = json.Unmarshal(plainJSON, &req)
				}

				commCipher, _ := hex.DecodeString(req.CommunicateKey)
				//nolint:staticcheck // Mock server decrypting RSA_V1.5 in test
				capturedCommKey, _ = rsa.DecryptPKCS1v15(rand.Reader, privKey, commCipher)

				resp := LoginResp{
					Name:          "OPUserLogin",
					Ret:           100,
					SessionID:     "0x000000CC",
					AliveInterval: 20,
					DeviceType:    "IPC",
				}
				respData, _ := json.Marshal(resp)
				respTerm := append(respData, 0x00)
				rHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0xCC,
					Sequence:   hdr.Sequence,
					MsgID:      MsgLoginResp,
					DataLength: uint32(len(respTerm)),
				}
				_, _ = conn.Write(append(rHdr.Encode(), respTerm...))

			case MsgTransStartReq: // 1578 (OPTrans RS232 start)
				if len(cleanPayload) > 0 && cleanPayload[0] != '{' {
					decB64, _ := base64.StdEncoding.DecodeString(cleanPayload)
					plain, _ := decryptAES128CBC(capturedCommKey, decB64)
					if strings.Contains(string(plain), "OPTrans") {
						receivedEncrypted1578 <- true
					}
				}

				respJSON := []byte(`{"Name":"OPTrans","Ret":100}`)
				encResp, _ := encryptAES128CBC(capturedCommKey, respJSON)
				b64Resp := base64.StdEncoding.EncodeToString(encResp)
				respTerm := append([]byte(b64Resp), 0x00)

				rHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0xCC,
					Sequence:   hdr.Sequence,
					MsgID:      MsgTransStartResp, // 1579
					DataLength: uint32(len(respTerm)),
				}
				_, _ = conn.Write(append(rHdr.Encode(), respTerm...))

			case MsgTransSendData: // 1572 (MCU commands via OPTrans)
				var plainCmd string
				if len(cleanPayload) > 0 && cleanPayload[0] != '{' {
					decB64, _ := base64.StdEncoding.DecodeString(cleanPayload)
					plain, _ := decryptAES128CBC(capturedCommKey, decB64)
					plainCmd = string(plain)
				} else {
					plainCmd = cleanPayload
				}

				if strings.Contains(plainCmd, "BMdU") {
					receivedEncrypted1572Light <- true
				} else if strings.Contains(plainCmd, "BFbU") {
					receivedEncrypted1572Query <- true
				}

				// 1. Send MsgTransSendResp (1573) ack
				respJSON := []byte(`{"Name":"OPTrans","Ret":100}`)
				encResp, _ := encryptAES128CBC(capturedCommKey, respJSON)
				b64Resp := base64.StdEncoding.EncodeToString(encResp)
				respTerm := append([]byte(b64Resp), 0x00)

				rHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0xCC,
					Sequence:   hdr.Sequence,
					MsgID:      MsgTransSendResp, // 1573
					DataLength: uint32(len(respTerm)),
				}
				_, _ = conn.Write(append(rHdr.Encode(), respTerm...))

				// 2. Immediately push unencrypted MsgTransSerialData (1582) telemetry frame
				// Mode 'd' indicates light on (conversion 3)
				telemetryData := []byte("BpbndzazazOU\x00")
				tHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0xCC,
					Sequence:   hdr.Sequence + 1,
					MsgID:      MsgTransSerialData, // 1582
					DataLength: uint32(len(telemetryData)),
				}
				_, _ = conn.Write(append(tHdr.Encode(), telemetryData...))

			case MsgKeepAliveReq: // 1006 (SendKeepAlive)
				if len(cleanPayload) > 0 && cleanPayload[0] != '{' {
					decB64, _ := base64.StdEncoding.DecodeString(cleanPayload)
					plain, _ := decryptAES128CBC(capturedCommKey, decB64)
					if strings.Contains(string(plain), "KeepAlive") {
						receivedEncrypted1006 <- true
					}
				}

				respJSON := []byte(`{"Name":"KeepAlive","Ret":100}`)
				encResp, _ := encryptAES128CBC(capturedCommKey, respJSON)
				b64Resp := base64.StdEncoding.EncodeToString(encResp)
				respTerm := append([]byte(b64Resp), 0x00)

				rHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0xCC,
					Sequence:   hdr.Sequence,
					MsgID:      MsgKeepAliveResp, // 1007
					DataLength: uint32(len(respTerm)),
				}
				_, _ = conn.Write(append(rHdr.Encode(), respTerm...))

			default:
				respJSON := []byte(`{"Ret":100}`)
				encResp, _ := encryptAES128CBC(capturedCommKey, respJSON)
				b64Resp := base64.StdEncoding.EncodeToString(encResp)
				respTerm := append([]byte(b64Resp), 0x00)
				rHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0xCC,
					Sequence:   hdr.Sequence,
					MsgID:      hdr.MsgID + 1,
					DataLength: uint32(len(respTerm)),
				}
				_, _ = conn.Write(append(rHdr.Encode(), respTerm...))
			}
		}
	}()

	client := NewClient("127.0.0.1", port, "admin", "testCameraPassword")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := client.Connect(ctx); err != nil {
		t.Fatalf("failed to connect: %v", err)
	}
	defer func() { _ = client.Close() }()

	if !client.IsLoggedIn() {
		t.Fatal("expected client to be logged in")
	}

	// Verify MsgTransStartReq (1578) was sent automatically on login
	select {
	case <-receivedEncrypted1578:
	case <-time.After(1 * time.Second):
		t.Error("timed out waiting for encrypted MsgTransStartReq (1578)")
	}

	// 1. Test SetLightState via MsgTransSendData (1572) -> "BMdU"
	if err := client.SetLightState(true); err != nil {
		t.Fatalf("SetLightState failed: %v", err)
	}
	select {
	case <-receivedEncrypted1572Light:
	case <-time.After(1 * time.Second):
		t.Error("timed out waiting for encrypted MsgID 1572 (Light ON BMdU)")
	}

	// 2. Test QueryMCUConfig via MsgTransSendData (1572) -> "BFbU"
	mcuCfg, err := client.QueryMCUConfig()
	if err != nil {
		t.Fatalf("QueryMCUConfig failed: %v", err)
	}
	if mcuCfg == nil || !mcuCfg.IsLightOn() {
		t.Errorf("expected light on in mcuCfg, got %+v", mcuCfg)
	}
	select {
	case <-receivedEncrypted1572Query:
	case <-time.After(1 * time.Second):
		t.Error("timed out waiting for encrypted MsgID 1572 (Query BFbU)")
	}

	// 3. Test QueryLightState using the received telemetry
	lightOn, err := client.QueryLightState()
	if err != nil {
		t.Fatalf("QueryLightState failed: %v", err)
	}
	if !lightOn {
		t.Error("expected lightOn == true")
	}

	// 4. Test SendKeepAlive (MsgID 1006)
	if err := client.SendKeepAlive(); err != nil {
		t.Fatalf("SendKeepAlive failed: %v", err)
	}
	select {
	case <-receivedEncrypted1006:
	case <-time.After(1 * time.Second):
		t.Error("timed out waiting for encrypted MsgID 1006")
	}
}

func TestMCUTelemetryLiveTraces(t *testing.T) {
	// Test the actual live telemetry strings captured from Steinel L 620 CAM
	// 1. Idle (Sensor Mode / Off): "BpbnbzasazOU" (Issue #45)
	cfg1, err := ParseMCUString("BpbnbzasazOU")
	if err != nil {
		t.Fatalf("failed to parse live frame 1: %v", err)
	}
	if cfg1.IsLightOn() {
		t.Errorf("expected light off in frame 1, got mode %d", cfg1.Mode)
	}
	if cfg1.Mode != 1 { // 'b' == 1 (Sensor Auto)
		t.Errorf("expected mode 1, got %d", cfg1.Mode)
	}
	// 'n' = 13 -> 25 - 13 = 12 -> LuxTable[12] = 100 Lux
	if cfg1.TwilightLux != 100 {
		t.Errorf("expected 100 lux in frame 1, got %d", cfg1.TwilightLux)
	}
	// 'b' = 1 -> 1 * 60 = 60s (1 min)
	if cfg1.HighlightDelaySec != 60 {
		t.Errorf("expected 60s delay in frame 1, got %d", cfg1.HighlightDelaySec)
	}
	// 's' = 18 -> 18 * 4 = 72%
	if cfg1.Highlight != 72 {
		t.Errorf("expected 72%% highlight in frame 1, got %d", cfg1.Highlight)
	}

	// 2. Light ON (Continuous Mode): "BpbndzazazOU"
	cfg2, err := ParseMCUString("BpbndzazazOU")
	if err != nil {
		t.Fatalf("failed to parse live frame 2: %v", err)
	}
	if !cfg2.IsLightOn() {
		t.Errorf("expected light on in frame 2, got mode %d", cfg2.Mode)
	}
	if cfg2.Mode != 3 { // 'd' == 3 (Continuous Light)
		t.Errorf("expected mode 3, got %d", cfg2.Mode)
	}

	// 3. Highlight changed to 68%: "BpbnbzarazOU"
	cfg4, err := ParseMCUString("BpbnbzarazOU")
	if err != nil {
		t.Fatalf("failed to parse live frame 4: %v", err)
	}
	// 'r' = 17 -> 17 * 4 = 68%
	if cfg4.Highlight != 68 {
		t.Errorf("expected 68%% highlight in frame 4, got %d", cfg4.Highlight)
	}

	// 4. Live frame from Tracelog.txt (Issue #45 with 175 Lux): "BpbkbzacazOU"
	cfg5, err := ParseMCUString("BpbkbzacazOU")
	if err != nil {
		t.Fatalf("failed to parse live frame 5: %v", err)
	}
	// 'p' = 15 -> Medium -> 6m
	if cfg5.Distance != 6 {
		t.Errorf("expected 6m distance in frame 5, got %d", cfg5.Distance)
	}
	// 'b' = 1 -> 60s (1 min)
	if cfg5.HighlightDelaySec != 60 {
		t.Errorf("expected 60s delay in frame 5, got %d", cfg5.HighlightDelaySec)
	}
	// 'k' = 10 -> 25 - 10 = 15 -> LuxTable[15] = 175 Lux
	if cfg5.TwilightLux != 175 {
		t.Errorf("expected 175 lux in frame 5, got %d", cfg5.TwilightLux)
	}
	// 'b' = 1 (Sensor Auto)
	if cfg5.Mode != 1 || cfg5.IsLightOn() {
		t.Errorf("expected sensor auto mode (light off) in frame 5, got mode %d", cfg5.Mode)
	}
	// 'a' = 0 (Lowlight Off)
	if cfg5.Lowlight != 0 {
		t.Errorf("expected 0%% lowlight in frame 5, got %d", cfg5.Lowlight)
	}
}

func TestFragmentedTelemetryReassembly(t *testing.T) {
	client := NewClient("127.0.0.1", 34567, "admin", "secret")

	// Chunk 1: "Bpbkbzac" (8 bytes, without terminating 'U')
	client.handleTelemetryPushLocked("Bpbkbzac")
	if client.GetLastMCUConfig() != nil {
		t.Errorf("expected nil config before receiving terminating 'U', got %+v", client.GetLastMCUConfig())
	}
	if client.telemetryBuf != "Bpbkbzac" {
		t.Errorf("expected buffered fragment 'Bpbkbzac', got %q", client.telemetryBuf)
	}

	// Chunk 2: "azOU" (4 bytes, terminating with 'U')
	client.handleTelemetryPushLocked("azOU")
	cfg := client.GetLastMCUConfig()
	if cfg == nil {
		t.Fatal("expected reassembled MCUConfig, got nil")
	}
	if client.telemetryBuf != "" {
		t.Errorf("expected cleared telemetryBuf, got %q", client.telemetryBuf)
	}

	// Verify fields of reassembled "BpbkbzacazOU"
	if cfg.Distance != 6 {
		t.Errorf("expected 6m distance, got %d", cfg.Distance)
	}
	if cfg.HighlightDelaySec != 60 {
		t.Errorf("expected 60s delay, got %d", cfg.HighlightDelaySec)
	}
	if cfg.TwilightLux != 175 {
		t.Errorf("expected 175 lux, got %d", cfg.TwilightLux)
	}
	if cfg.IsLightOn() {
		t.Errorf("expected light off in reassembled frame")
	}
}

func TestEnsureH264Encoding(t *testing.T) {
	// 1. Test case: Already H.264 -> No set request needed
	t.Run("AlreadyH264", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("failed to listen: %v", err)
		}
		defer func() { _ = listener.Close() }()

		port := listener.Addr().(*net.TCPAddr).Port

		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()

			for {
				hdrBytes := make([]byte, 20)
				if _, err := io.ReadFull(conn, hdrBytes); err != nil {
					return
				}
				hdr, err := DecodeHeader(hdrBytes)
				if err != nil {
					return
				}

				payload := make([]byte, hdr.DataLength)
				if _, err := io.ReadFull(conn, payload); err != nil {
					return
				}

				switch hdr.MsgID {
				case MsgMonitorClaimReq:
					respPayload := []byte(`{"Ret":-100}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0,
						Sequence:   hdr.Sequence,
						MsgID:      MsgMonitorClaimResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgLoginReq:
					respPayload := []byte(`{"Ret":100,"SessionID":"0x00000001"}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x01,
						Sequence:   hdr.Sequence,
						MsgID:      MsgLoginResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgTransStartReq:
					respPayload := []byte(`{"Ret":100,"SessionID":"0x00000001"}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x01,
						Sequence:   hdr.Sequence,
						MsgID:      MsgTransStartResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgLogoutReq:
					respPayload := []byte(`{"Ret":100,"SessionID":"0x00000001"}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x01,
						Sequence:   hdr.Sequence,
						MsgID:      MsgLogoutResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgConfigGetReq:
					respPayload := []byte(`{"Name":"Simplify.Encode","Ret":100,"SessionID":"0x00000001","Simplify.Encode":[{"MainFormat":{"AudioEnable":true,"Video":{"Compression":"H.264","Resolution":"1080P","FPS":25,"BitRate":2048}}}]}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x01,
						Sequence:   hdr.Sequence,
						MsgID:      MsgConfigGetResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgConfigSetReq:
					t.Errorf("unexpected MsgConfigSetReq sent when stream is already H.264")
				}
			}
		}()

		client := NewClient("127.0.0.1", port, "admin", "")
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if err := client.Connect(ctx); err != nil {
			t.Fatalf("failed to connect: %v", err)
		}
		defer func() { _ = client.Close() }()

		if err := client.EnsureH264Encoding(); err != nil {
			t.Fatalf("EnsureH264Encoding failed: %v", err)
		}
	})

	// 2. Test case: Camera has H.265 -> Reconfigures to H.264 via MsgConfigSetReq
	t.Run("SwitchFromH265ToH264", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("failed to listen: %v", err)
		}
		defer func() { _ = listener.Close() }()

		port := listener.Addr().(*net.TCPAddr).Port
		setReceived := make(chan struct{}, 1)

		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()

			for {
				hdrBytes := make([]byte, 20)
				if _, err := io.ReadFull(conn, hdrBytes); err != nil {
					return
				}
				hdr, err := DecodeHeader(hdrBytes)
				if err != nil {
					return
				}

				payload := make([]byte, hdr.DataLength)
				if _, err := io.ReadFull(conn, payload); err != nil {
					return
				}

				switch hdr.MsgID {
				case MsgMonitorClaimReq:
					respPayload := []byte(`{"Ret":-100}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0,
						Sequence:   hdr.Sequence,
						MsgID:      MsgMonitorClaimResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgLoginReq:
					respPayload := []byte(`{"Ret":100,"SessionID":"0x00000002"}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x02,
						Sequence:   hdr.Sequence,
						MsgID:      MsgLoginResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgTransStartReq:
					respPayload := []byte(`{"Ret":100,"SessionID":"0x00000002"}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x02,
						Sequence:   hdr.Sequence,
						MsgID:      MsgTransStartResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgLogoutReq:
					respPayload := []byte(`{"Ret":100,"SessionID":"0x00000002"}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x02,
						Sequence:   hdr.Sequence,
						MsgID:      MsgLogoutResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgConfigGetReq:
					respPayload := []byte(`{"Name":"Simplify.Encode","Ret":100,"SessionID":"0x00000002","Simplify.Encode":[{"MainFormat":{"AudioEnable":true,"Video":{"Compression":"H.265","Resolution":"1080P","FPS":25,"BitRate":2048}}}]}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x02,
						Sequence:   hdr.Sequence,
						MsgID:      MsgConfigGetResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgConfigSetReq:
					// Verify set payload contains "H.264"
					if !strings.Contains(string(payload), `"Compression":"H.264"`) {
						t.Errorf("expected set payload to contain H.264, got %s", string(payload))
					}
					select {
					case setReceived <- struct{}{}:
					default:
					}
					respPayload := []byte(`{"Name":"Simplify.Encode","Ret":100,"SessionID":"0x00000002"}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x02,
						Sequence:   hdr.Sequence,
						MsgID:      MsgConfigSetResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				}
			}
		}()

		client := NewClient("127.0.0.1", port, "admin", "")
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if err := client.Connect(ctx); err != nil {
			t.Fatalf("failed to connect: %v", err)
		}
		defer func() { _ = client.Close() }()

		if err := client.EnsureH264Encoding(); err != nil {
			t.Fatalf("EnsureH264Encoding failed: %v", err)
		}

		select {
		case <-setReceived:
			// Expected! Set request was received with H.264
		case <-time.After(1 * time.Second):
			t.Fatal("timed out waiting for MsgConfigSetReq to switch to H.264")
		}
	})

	// 3. Test case: MainFormat is H.264, but ExtraFormat is H.265 -> Reconfigures ExtraFormat to H.264
	t.Run("SwitchExtraFormatFromH265ToH264", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("failed to listen: %v", err)
		}
		defer func() { _ = listener.Close() }()

		port := listener.Addr().(*net.TCPAddr).Port
		setReceived := make(chan struct{}, 1)

		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()

			for {
				hdrBytes := make([]byte, 20)
				if _, err := io.ReadFull(conn, hdrBytes); err != nil {
					return
				}
				hdr, err := DecodeHeader(hdrBytes)
				if err != nil {
					return
				}

				payload := make([]byte, hdr.DataLength)
				if _, err := io.ReadFull(conn, payload); err != nil {
					return
				}

				switch hdr.MsgID {
				case MsgMonitorClaimReq:
					respPayload := []byte(`{"Ret":-100}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0,
						Sequence:   hdr.Sequence,
						MsgID:      MsgMonitorClaimResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgLoginReq:
					respPayload := []byte(`{"Ret":100,"SessionID":"0x00000001"}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x01,
						Sequence:   hdr.Sequence,
						MsgID:      MsgLoginResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgTransStartReq:
					respPayload := []byte(`{"Ret":100,"SessionID":"0x00000001"}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x01,
						Sequence:   hdr.Sequence,
						MsgID:      MsgTransStartResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgLogoutReq:
					respPayload := []byte(`{"Ret":100,"SessionID":"0x00000001"}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x01,
						Sequence:   hdr.Sequence,
						MsgID:      MsgLogoutResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgConfigGetReq:
					// Return MainFormat as H.264 (25 FPS, 1080P), but ExtraFormat as H.265 (15 FPS, 360P)
					respPayload := []byte(`{"Name":"Simplify.Encode","Ret":100,"SessionID":"0x00000001","Simplify.Encode":[{"MainFormat":{"AudioEnable":true,"Video":{"Compression":"H.264","Resolution":"1080P","FPS":25,"BitRate":2048}},"ExtraFormat":{"AudioEnable":true,"Video":{"Compression":"H.265","Resolution":"360P","FPS":15,"BitRate":512}}}]}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x01,
						Sequence:   hdr.Sequence,
						MsgID:      MsgConfigGetResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				case MsgConfigSetReq:
					var req struct {
						SimplifyEncode []SimplifyEncodeItem `json:"Simplify.Encode"`
					}
					payloadClean := bytes.TrimRight(payload, "\x00")
					if err := json.Unmarshal(payloadClean, &req); err == nil && len(req.SimplifyEncode) > 0 {
						if req.SimplifyEncode[0].ExtraFormat.Video.Compression == "H.264" {
							setReceived <- struct{}{}
						}
					}
					respPayload := []byte(`{"Name":"Simplify.Encode","Ret":100,"SessionID":"0x00000001"}` + "\x00")
					respHdr := Header{
						Magic:      HeaderMagic,
						Channel:    1,
						SessionID:  0x01,
						Sequence:   hdr.Sequence,
						MsgID:      MsgConfigSetResp,
						DataLength: uint32(len(respPayload)),
					}
					_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
				}
			}
		}()

		client := NewClient("127.0.0.1", port, "admin", "")
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if err := client.Connect(ctx); err != nil {
			t.Fatalf("failed to connect: %v", err)
		}
		defer func() { _ = client.Close() }()

		if err := client.EnsureH264Encoding(); err != nil {
			t.Fatalf("EnsureH264Encoding failed: %v", err)
		}

		select {
		case <-setReceived:
			// Expected! Set request was received with ExtraFormat converted to H.264
		case <-time.After(1 * time.Second):
			t.Fatal("timed out waiting for MsgConfigSetReq to switch ExtraFormat to H.264")
		}

		assert.Equal(t, 25, client.GetVideoFPS("Main"))
		assert.Equal(t, 15, client.GetVideoFPS("Extra1"))
		assert.Equal(t, "1080P", client.GetVideoResolution("Main"))
		assert.Equal(t, "360P", client.GetVideoResolution("Extra1"))
	})
}

func TestSuperviseSofiaLoop(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer func() { _ = listener.Close() }()

	port := listener.Addr().(*net.TCPAddr).Port

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		for {
			hdrBytes := make([]byte, 20)
			if _, err := io.ReadFull(conn, hdrBytes); err != nil {
				return
			}
			hdr, err := DecodeHeader(hdrBytes)
			if err != nil {
				return
			}

			payload := make([]byte, hdr.DataLength)
			if _, err := io.ReadFull(conn, payload); err != nil {
				return
			}

			switch hdr.MsgID {
			case MsgMonitorClaimReq:
				respPayload := []byte(`{"Ret":-100}` + "\x00")
				respHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0,
					Sequence:   hdr.Sequence,
					MsgID:      MsgMonitorClaimResp,
					DataLength: uint32(len(respPayload)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
			case MsgLoginReq:
				respPayload := []byte(`{"Ret":100,"SessionID":"0x00000005"}` + "\x00")
				respHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0x05,
					Sequence:   hdr.Sequence,
					MsgID:      MsgLoginResp,
					DataLength: uint32(len(respPayload)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
			case MsgTransStartReq:
				respPayload := []byte(`{"Ret":100,"SessionID":"0x00000005"}` + "\x00")
				respHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0x05,
					Sequence:   hdr.Sequence,
					MsgID:      MsgTransStartResp,
					DataLength: uint32(len(respPayload)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
			case MsgLogoutReq:
				respPayload := []byte(`{"Ret":100,"SessionID":"0x00000005"}` + "\x00")
				respHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0x05,
					Sequence:   hdr.Sequence,
					MsgID:      MsgLogoutResp,
					DataLength: uint32(len(respPayload)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
			case MsgConfigGetReq:
				respPayload := []byte(`{"Name":"NetWork.RTSP","Ret":100,"SessionID":"0x00000005","NetWork.RTSP":{"IsServer":true}}` + "\x00")
				respHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0x05,
					Sequence:   hdr.Sequence,
					MsgID:      MsgConfigGetResp,
					DataLength: uint32(len(respPayload)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
			case MsgConfigSetReq:
				respPayload := []byte(`{"Ret":100,"SessionID":"0x00000005"}` + "\x00")
				respHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0x05,
					Sequence:   hdr.Sequence,
					MsgID:      MsgConfigSetResp,
					DataLength: uint32(len(respPayload)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
			case MsgTransSendData:
				respPayload := []byte(`{"Name":"OPTrans","Ret":100,"SessionID":"0x00000005"}` + "\x00")
				respHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0x05,
					Sequence:   hdr.Sequence,
					MsgID:      MsgTransSendResp,
					DataLength: uint32(len(respPayload)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
			case MsgSysManagerReq:
				respPayload := []byte(`{"Ret":607,"SessionID":"0x00000005"}` + "\x00")
				respHdr := Header{
					Magic:      HeaderMagic,
					Channel:    1,
					SessionID:  0x05,
					Sequence:   hdr.Sequence,
					MsgID:      MsgSysManagerResp,
					DataLength: uint32(len(respPayload)),
				}
				_, _ = conn.Write(append(respHdr.Encode(), respPayload...))
			}
		}
	}()

	d := NewDriver("127.0.0.1", "admin", "", "1080p", nil, nil)
	d.client.addr = fmt.Sprintf("127.0.0.1:%d", port) // point to mock port
	defer func() { _ = d.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	go d.superviseSofiaLoop(ctx)

	// Wait until client is logged in via the background supervisor
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if d.client.IsLoggedIn() {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	if !d.client.IsLoggedIn() {
		t.Fatal("expected client to be logged in via background supervisor")
	}
	if d.client.GetSessionID() != 0x05 {
		t.Errorf("expected session ID 0x05, got 0x%08X", d.client.GetSessionID())
	}
}

func TestClientCloseReconnectNoPanic(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()

	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				buf := make([]byte, 1024)
				for {
					n, err := c.Read(buf)
					if err != nil || n < HeaderLength {
						return
					}
					hdr, err := DecodeHeader(buf[:HeaderLength])
					if err != nil {
						return
					}
					switch hdr.MsgID {
					case MsgLoginReq:
						resp := LoginResp{
							Name:      "OPUserLogin",
							Ret:       100,
							SessionID: "0x00000001",
						}
						respData, _ := json.Marshal(resp)
						respTerm := append(respData, 0x00)
						rHdr := Header{
							Magic:      HeaderMagic,
							Channel:    0,
							SessionID:  0x01,
							Sequence:   hdr.Sequence,
							MsgID:      MsgLoginResp,
							DataLength: uint32(len(respTerm)),
						}
						_, _ = c.Write(append(rHdr.Encode(), respTerm...))
					default:
						respPayload := []byte(`{"Ret":100}`)
						respTerm := append(respPayload, 0x00)
						respHdr := &Header{
							Magic:      HeaderMagic,
							Channel:    hdr.Channel,
							SessionID:  hdr.SessionID,
							Sequence:   hdr.Sequence,
							MsgID:      hdr.MsgID + 1,
							DataLength: uint32(len(respTerm)),
						}
						_, _ = c.Write(append(respHdr.Encode(), respTerm...))
					}
				}
			}(conn)
		}
	}()

	client := NewClient("127.0.0.1", l.Addr().(*net.TCPAddr).Port, "admin", "")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// 1. First Connect & Close
	err = client.Connect(ctx)
	require.NoError(t, err)
	err = client.Close()
	require.NoError(t, err)

	// 2. Second Connect & Close (must NOT panic on closing closed channel)
	err = client.Connect(ctx)
	require.NoError(t, err)
	err = client.Close()
	require.NoError(t, err)

	// 3. Duplicate Close (must be idempotent and NOT panic)
	err = client.Close()
	require.NoError(t, err)
}

func TestSendRawPacketTimeoutClosesConn(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()

	// Mock server that accepts connection but never replies, simulating timeout
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				buf := make([]byte, 1024)
				_, _ = c.Read(buf)
				time.Sleep(1 * time.Second)
				_ = c.Close()
			}(conn)
		}
	}()

	client := NewClient("127.0.0.1", l.Addr().(*net.TCPAddr).Port, "admin", "")
	conn, err := net.Dial("tcp", l.Addr().String())
	require.NoError(t, err)
	client.conn = conn
	client.isLoggedIn = true

	// Send raw packet with an expired deadline
	client.mu.Lock()
	_ = client.conn.SetDeadline(time.Now().Add(-10 * time.Millisecond))
	_, _, sendErr := client.sendRawPacketWithHeaderLocked(MsgFileSearchReq, 0, 0, 0x01, []byte("{}"))
	client.mu.Unlock()

	require.Error(t, sendErr)
	assert.Nil(t, client.conn, "client.conn must be nil after timeout to prevent desynchronization")
	assert.False(t, client.isLoggedIn, "client.isLoggedIn must be false after connection loss")
}

func TestClientConnectNilConnOnFailure(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()

	// Server accepts and immediately closes to trigger EOF during login
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()

	client := NewClient("127.0.0.1", l.Addr().(*net.TCPAddr).Port, "admin", "")
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	// Connect must cleanly return error without panicking on nil c.conn
	err = client.Connect(ctx)
	require.Error(t, err)
	assert.Nil(t, client.conn)
}

type mockOnDemandRTSPServer struct {
	clients atomic.Int64
}

func (m *mockOnDemandRTSPServer) WriteVideoPacket(pkt *rtp.Packet)                                {}
func (m *mockOnDemandRTSPServer) WriteAACFrame(au []byte, pts time.Duration)                      {}
func (m *mockOnDemandRTSPServer) WriteAudioPacket(pkt *rtp.Packet)                                {}
func (m *mockOnDemandRTSPServer) GetAudioCodec() string                                           { return "aac" }
func (m *mockOnDemandRTSPServer) SetAudioBackchannelHandler(handler rtsp.AudioBackchannelHandler) {}
func (m *mockOnDemandRTSPServer) SetOnPlayHandler(handler rtsp.OnPlayHandler)                     {}
func (m *mockOnDemandRTSPServer) VideoCodec() string                                              { return rtsp.VideoCodecH264 }
func (m *mockOnDemandRTSPServer) SetVideoCodec(codec string) bool                                 { return false }
func (m *mockOnDemandRTSPServer) SetH264Parameters(sps, pps []byte)                               {}
func (m *mockOnDemandRTSPServer) SetH265Parameters(vps, sps, pps []byte)                          {}
func (m *mockOnDemandRTSPServer) ActiveClients() int64                                            { return m.clients.Load() }

var _ rtsp.MediaStream = (*mockOnDemandRTSPServer)(nil)

func TestDriverOnDemandStreaming(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()

	port := l.Addr().(*net.TCPAddr).Port

	// Mock Sofia server handling login, OPTrans and OPMonitor
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				buf := make([]byte, 1024)
				for {
					n, err := c.Read(buf)
					if err != nil || n < HeaderLength {
						return
					}
					hdr, err := DecodeHeader(buf[:HeaderLength])
					if err != nil {
						return
					}
					switch hdr.MsgID {
					case MsgLoginReq:
						resp, _ := json.Marshal(LoginResp{Ret: 100, SessionID: "0x0A"})
						respHdr := Header{Magic: HeaderMagic, SessionID: 0x0A, Sequence: hdr.Sequence, MsgID: MsgLoginResp, DataLength: uint32(len(resp) + 2)}
						_, _ = c.Write(append(respHdr.Encode(), append(resp, 0x0A, 0x00)...))
					case MsgTransStartReq:
						resp, _ := json.Marshal(map[string]interface{}{"Ret": 100, "SessionID": "0x0000000A"})
						respHdr := Header{Magic: HeaderMagic, SessionID: 0x0A, Sequence: hdr.Sequence, MsgID: MsgTransStartResp, DataLength: uint32(len(resp) + 2)}
						_, _ = c.Write(append(respHdr.Encode(), append(resp, 0x0A, 0x00)...))
					case MsgMonitorClaimReq, MsgMonitorClaimResp:
						resp := []byte(`{"Name":"OPMonitor","Ret":100}` + "\x00")
						respHdr := Header{Magic: HeaderMagic, SessionID: 0x0A, Sequence: hdr.Sequence, MsgID: MsgMonitorClaimResp, DataLength: uint32(len(resp))}
						_, _ = c.Write(append(respHdr.Encode(), resp...))
					case MsgMonitorStartReq:
						resp := []byte(`{"Name":"OPMonitor","Ret":100}` + "\x00")
						respHdr := Header{Magic: HeaderMagic, SessionID: 0x0A, Sequence: hdr.Sequence, MsgID: MsgMonitorStartResp, DataLength: uint32(len(resp))}
						_, _ = c.Write(append(respHdr.Encode(), resp...))
					default:
						resp := []byte(`{"Ret":100}` + "\x00")
						respHdr := Header{Magic: HeaderMagic, SessionID: 0x0A, Sequence: hdr.Sequence, MsgID: hdr.MsgID + 1, DataLength: uint32(len(resp))}
						_, _ = c.Write(append(respHdr.Encode(), resp...))
					}
				}
			}(conn)
		}
	}()

	mockStream := &mockOnDemandRTSPServer{}
	d := NewDriver("127.0.0.1", "admin", "", "1080p", mockStream, nil)
	d.client.addr = fmt.Sprintf("127.0.0.1:%d", port)
	d.sofiaStream.port = port
	defer func() { _ = d.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Start with 0 active clients
	mockStream.clients.Store(0)
	err = d.Start(ctx)
	require.NoError(t, err)

	// Stream must NOT be running when active clients == 0 (On-Demand idle)
	assert.False(t, d.sofiaStream.IsRunning(), "Sofia stream must remain idle when ActiveClients == 0")

	// Trigger on-demand streaming when an RTSP client connects
	mockStream.clients.Store(1)
	d.RequestKeyframe()

	// Wait for stream to start
	require.Eventually(t, func() bool {
		return d.sofiaStream.IsRunning()
	}, 2*time.Second, 50*time.Millisecond, "Sofia stream must start when an active client connects")

	// Stop stream when clients disconnect
	d.stopSofiaStream()
	assert.False(t, d.sofiaStream.IsRunning(), "Sofia stream must stop when stopSofiaStream is invoked")
}

func TestDriver_SetResolution(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()

	port := l.Addr().(*net.TCPAddr).Port

	var lastClaimStreamType atomic.Pointer[string]
	var lastStartStreamType atomic.Pointer[string]

	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				buf := make([]byte, 2048)
				for {
					n, err := c.Read(buf)
					if err != nil || n < HeaderLength {
						return
					}
					hdr, err := DecodeHeader(buf[:HeaderLength])
					if err != nil {
						return
					}
					payload := buf[HeaderLength:n]
					switch hdr.MsgID {
					case MsgLoginReq:
						resp, _ := json.Marshal(LoginResp{Ret: 100, SessionID: "0x0A"})
						respHdr := Header{Magic: HeaderMagic, SessionID: 0x0A, Sequence: hdr.Sequence, MsgID: MsgLoginResp, DataLength: uint32(len(resp) + 2)}
						_, _ = c.Write(append(respHdr.Encode(), append(resp, 0x0A, 0x00)...))
					case MsgTransStartReq:
						resp, _ := json.Marshal(map[string]interface{}{"Ret": 100, "SessionID": "0x0000000A"})
						respHdr := Header{Magic: HeaderMagic, SessionID: 0x0A, Sequence: hdr.Sequence, MsgID: MsgTransStartResp, DataLength: uint32(len(resp) + 2)}
						_, _ = c.Write(append(respHdr.Encode(), append(resp, 0x0A, 0x00)...))
					case MsgMonitorClaimReq, MsgMonitorClaimResp:
						var claimReq OPMonitorReq
						clean := strings.TrimRight(string(payload), "\x00\r\n ")
						if json.Unmarshal([]byte(clean), &claimReq) == nil && claimReq.OPMonitor.Parameter != nil {
							st := claimReq.OPMonitor.Parameter.StreamType
							lastClaimStreamType.Store(&st)
						}
						resp := []byte(`{"Name":"OPMonitor","Ret":100}` + "\x00")
						respHdr := Header{Magic: HeaderMagic, SessionID: 0x0A, Sequence: hdr.Sequence, MsgID: MsgMonitorClaimResp, DataLength: uint32(len(resp))}
						_, _ = c.Write(append(respHdr.Encode(), resp...))
					case MsgMonitorStartReq:
						var startReq OPMonitorReq
						clean := strings.TrimRight(string(payload), "\x00\r\n ")
						if json.Unmarshal([]byte(clean), &startReq) == nil && startReq.OPMonitor.Parameter != nil {
							if startReq.OPMonitor.Action == "Start" {
								st := startReq.OPMonitor.Parameter.StreamType
								lastStartStreamType.Store(&st)
							}
						}
						resp := []byte(`{"Name":"OPMonitor","Ret":100}` + "\x00")
						respHdr := Header{Magic: HeaderMagic, SessionID: 0x0A, Sequence: hdr.Sequence, MsgID: MsgMonitorStartResp, DataLength: uint32(len(resp))}
						_, _ = c.Write(append(respHdr.Encode(), resp...))
					default:
						resp := []byte(`{"Ret":100}` + "\x00")
						respHdr := Header{Magic: HeaderMagic, SessionID: 0x0A, Sequence: hdr.Sequence, MsgID: hdr.MsgID + 1, DataLength: uint32(len(resp))}
						_, _ = c.Write(append(respHdr.Encode(), resp...))
					}
				}
			}(conn)
		}
	}()

	mockStream := &mockOnDemandRTSPServer{}
	bus := events.NewBus()

	// 1. Initialize Driver with 360p resolution
	d := NewDriver("127.0.0.1", "admin", "", "360p", mockStream, bus)
	d.client.addr = fmt.Sprintf("127.0.0.1:%d", port)
	d.sofiaStream.port = port
	defer func() { _ = d.Close() }()

	assert.Equal(t, "360p", d.resolution)
	assert.Equal(t, "Extra1", d.sofiaStream.StreamType(), "360p must map to Extra1 stream type in SofiaStream")
	assert.Nil(t, d.ingest, "Fallback RTSP ingest must remain nil when initialized")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mockStream.clients.Store(0)
	err = d.Start(ctx)
	require.NoError(t, err)

	// Ingest must remain nil after Sofia connects successfully
	d.ingestMu.Lock()
	initialIng := d.ingest
	d.ingestMu.Unlock()
	assert.Nil(t, initialIng, "Ingest must not be started when Sofia connects")

	// 2. Trigger on-demand streaming to start the Sofia stream
	mockStream.clients.Store(1)
	d.RequestKeyframe()

	require.Eventually(t, func() bool {
		return d.sofiaStream.IsRunning()
	}, 2*time.Second, 50*time.Millisecond, "Sofia stream must start")

	// Verify that claim and start used Extra1
	if claimST := lastClaimStreamType.Load(); assert.NotNil(t, claimST) {
		assert.Equal(t, "Extra1", *claimST)
	}
	if startST := lastStartStreamType.Load(); assert.NotNil(t, startST) {
		assert.Equal(t, "Extra1", *startST)
	}

	// 3. Switch resolution to 720p via SetResolution
	err = d.SetResolution("720p")
	require.NoError(t, err)

	assert.Equal(t, "720p", d.resolution)
	assert.Equal(t, "Main", d.sofiaStream.StreamType(), "720p must map to Main stream type")
	assert.Equal(t, "720p", bus.GetStatus().Resolution)
	d.ingestMu.Lock()
	ingAfter720 := d.ingest
	d.ingestMu.Unlock()
	assert.Nil(t, ingAfter720, "Ingest must NOT be started when Sofia stream switches resolution")

	// Wait for restart and verify Main stream was requested
	require.Eventually(t, func() bool {
		st := lastStartStreamType.Load()
		return st != nil && *st == "Main"
	}, 2*time.Second, 50*time.Millisecond, "Sofia stream restart must request Main stream type")

	// 4. Switch resolution back to 360p
	err = d.SetResolution("360p")
	require.NoError(t, err)

	assert.Equal(t, "360p", d.resolution)
	assert.Equal(t, "Extra1", d.sofiaStream.StreamType(), "360p must map back to Extra1 stream type")
	assert.Equal(t, "360p", bus.GetStatus().Resolution)
	d.ingestMu.Lock()
	ingAfter360 := d.ingest
	d.ingestMu.Unlock()
	assert.Nil(t, ingAfter360, "Ingest must stay nil across resolution toggles")

	require.Eventually(t, func() bool {
		st := lastStartStreamType.Load()
		return st != nil && *st == "Extra1"
	}, 2*time.Second, 50*time.Millisecond, "Sofia stream restart must request Extra1 stream type")
}

func TestApplyMCUConfig_LowlightAllNight(t *testing.T) {
	bus := events.NewBus()
	d := &Driver{eventBus: bus}

	mcuCfg := &MCUConfig{
		Mode:             1,
		Lowlight:         20,
		LowlightDuration: "all_night",
	}
	d.applyMCUConfig(mcuCfg)
	st := bus.GetStatus()
	assert.Equal(t, 24*60, st.LowlightTime)
	assert.Equal(t, 20, st.Lowlight)
}

func TestClient_AlarmPushNotification(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer func() { _ = ln.Close() }()

	port := ln.Addr().(*net.TCPAddr).Port
	var receivedAck atomic.Bool

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		for {
			hdrBuf := make([]byte, HeaderLength)
			if _, err := io.ReadFull(conn, hdrBuf); err != nil {
				return
			}
			hdr, _ := DecodeHeader(hdrBuf)
			payload := make([]byte, hdr.DataLength)
			if _, err := io.ReadFull(conn, payload); err != nil {
				return
			}

			var respPayload []byte
			var respMsgID uint16

			switch hdr.MsgID {
			case MsgLoginReq:
				respMsgID = MsgLoginResp
				resp := LoginResp{
					Name:      "OPUserLogin",
					Ret:       100,
					SessionID: "0x00000042",
				}
				respPayload, _ = json.Marshal(resp)
			case MsgAlarmResp:
				receivedAck.Store(true)
				continue
			default:
				respMsgID = hdr.MsgID + 1
				respPayload = []byte(`{"Ret":100}`)
			}

			respPayloadWithTerm := append(respPayload, 0x0A, 0x00)
			respHdr := Header{
				Magic:      HeaderMagic,
				Channel:    0,
				SessionID:  0x42,
				Sequence:   hdr.Sequence,
				MsgID:      respMsgID,
				DataLength: uint32(len(respPayloadWithTerm)),
			}
			_, _ = conn.Write(append(respHdr.Encode(), respPayloadWithTerm...))

			if hdr.MsgID == MsgLoginReq {
				// Send asynchronous MsgAlarmReq (1500)
				alarmPayload := []byte(`{"Name":"AlarmInfo","SessionID":"0x00000042","AlarmInfo":{"Event":"MotionDetect","State":"Start","Channel":0}}` + "\x00")
				alarmHdr := Header{
					Magic:      HeaderMagic,
					Channel:    0,
					SessionID:  0x42,
					Sequence:   999,
					MsgID:      MsgAlarmReq,
					DataLength: uint32(len(alarmPayload)),
				}
				_, _ = conn.Write(append(alarmHdr.Encode(), alarmPayload...))
			}
		}
	}()

	client := NewClient("127.0.0.1", port, "admin", "secret")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var alarmEvent string
	var alarmStart bool
	alarmCh := make(chan struct{}, 1)

	client.SetOnAlarm(func(event string, isStart bool) {
		alarmEvent = event
		alarmStart = isStart
		select {
		case alarmCh <- struct{}{}:
		default:
		}
	})

	if err := client.Connect(ctx); err != nil {
		t.Fatalf("failed to connect: %v", err)
	}
	defer func() { _ = client.Close() }()

	// Trigger a keepalive so socket drains the pending alarm packet
	_ = client.SendKeepAlive()

	select {
	case <-alarmCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for alarm callback")
	}

	assert.Equal(t, "MotionDetect", alarmEvent)
	assert.True(t, alarmStart)
	assert.Eventually(t, func() bool {
		return receivedAck.Load()
	}, 2*time.Second, 50*time.Millisecond, "client must send MsgAlarmResp acknowledgement")
}

func TestDriver_AlarmSetsMotion(t *testing.T) {
	bus := events.NewBus()
	d := &Driver{
		eventBus: bus,
	}

	var receivedMotion bool
	bus.SubscribeMotion(func(isMotion bool) {
		receivedMotion = isMotion
	})

	// 1. Simulate alarm start
	d.handleAlarmEvent("MotionDetect", true)
	assert.True(t, receivedMotion, "eventBus should have received motion=true")
	assert.True(t, bus.GetStatus().IsMotion, "bus status should be motion=true")

	// 2. Simulate alarm stop
	d.handleAlarmEvent("MotionDetect", false)
	assert.False(t, receivedMotion, "eventBus should have received motion=false")
	assert.False(t, bus.GetStatus().IsMotion, "bus status should be motion=false")
}

func TestDriver_ForceRTSPIngest(t *testing.T) {
	d := &Driver{}
	assert.False(t, d.ForceRTSPIngest())

	d.SetForceRTSPIngest(true)
	assert.True(t, d.ForceRTSPIngest())

	d.SetForceRTSPIngest(false)
	assert.False(t, d.ForceRTSPIngest())
}

func TestBuildSetLampModeCommand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		mode     string
		wantCmd  string
		wantCode int
		wantErr  bool
	}{
		{name: "on", mode: "on", wantCmd: "BMdU", wantCode: MCUModeContinuous},
		{name: "dauerlicht", mode: "Dauerlicht", wantCmd: "BMdU", wantCode: MCUModeContinuous},
		{name: "numeric on", mode: "1", wantCmd: "BMdU", wantCode: MCUModeContinuous},
		{name: "off maps to sensor", mode: "off", wantCmd: "BMbU", wantCode: MCUModeSensorAuto},
		{name: "auto maps to sensor", mode: "auto", wantCmd: "BMbU", wantCode: MCUModeSensorAuto},
		{name: "sensor", mode: "Sensor", wantCmd: "BMbU", wantCode: MCUModeSensorAuto},
		{name: "numeric sensor", mode: "2", wantCmd: "BMbU", wantCode: MCUModeSensorAuto},
		{name: "aus", mode: "aus", wantCmd: "BMaU", wantCode: MCUModeOff},
		{name: "numeric aus", mode: "0", wantCmd: "BMaU", wantCode: MCUModeOff},
		{name: "unknown mode returns error", mode: "invalid", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cmd, code, err := BuildSetLampModeCommand(tc.mode)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantCmd, cmd)
			assert.Equal(t, tc.wantCode, code)
		})
	}
}

func TestMCU_ModeTransitionFollowUpSyncAndRetry(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()

	var cmdsMu sync.Mutex
	var receivedCmds []string

	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		mcuMode := byte('b')
		syncedSinceModeCmd := true

		for {
			hdrBuf := make([]byte, HeaderLength)
			if _, readErr := io.ReadFull(conn, hdrBuf); readErr != nil {
				return
			}
			hdr, decErr := DecodeHeader(hdrBuf)
			if decErr != nil {
				return
			}
			payload := make([]byte, hdr.DataLength)
			if _, readErr := io.ReadFull(conn, payload); readErr != nil {
				return
			}
			clean := strings.TrimRight(string(payload), "\x00\r\n ")

			var respMsgID uint16
			var respPayload []byte
			switch hdr.MsgID {
			case MsgMonitorClaimReq:
				respMsgID = MsgMonitorClaimResp
				respPayload = []byte(`{"Ret":100,"LoginEncryptionType":{"MD5":true,"NONE":true,"RSA":false}}`)
			case MsgLoginReq:
				respMsgID = MsgLoginResp
				respPayload = []byte(`{"Ret":100,"SessionID":"0x00000042"}`)
			case MsgTransStartReq:
				respMsgID = MsgTransStartResp
				respPayload = []byte(`{"Name":"OPTrans","Ret":100}`)
			case MsgTransSendData:
				respMsgID = MsgTransSendResp
				respPayload = []byte(`{"Name":"OPTrans","Ret":100}`)
				cmdsMu.Lock()
				receivedCmds = append(receivedCmds, clean)
				cmdsMu.Unlock()

				switch clean {
				case "BMdU":
					mcuMode = 'd'
					syncedSinceModeCmd = false
				case "BMaU":
					mcuMode = 'a'
					syncedSinceModeCmd = false
				case "BMbU":
					if syncedSinceModeCmd {
						mcuMode = 'b'
					}
					syncedSinceModeCmd = false
				case "BFbU":
					syncedSinceModeCmd = true
				}
			default:
				respMsgID = hdr.MsgID + 1
				respPayload = []byte(`{"Ret":100}`)
			}

			respTerm := append(respPayload, 0x00)
			rHdr := Header{
				Magic:      HeaderMagic,
				SessionID:  0x42,
				Sequence:   hdr.Sequence,
				MsgID:      respMsgID,
				DataLength: uint32(len(respTerm)),
			}
			_, _ = conn.Write(append(rHdr.Encode(), respTerm...))

			if hdr.MsgID == MsgTransSendData && clean == "BFbU" {
				frame := fmt.Sprintf("Bkbw%czaqazoU\x00", mcuMode)
				tHdr := Header{
					Magic:      HeaderMagic,
					SessionID:  0x42,
					Sequence:   hdr.Sequence + 1,
					MsgID:      MsgTransSerialData,
					DataLength: uint32(len(frame)),
				}
				_, _ = conn.Write(append(tHdr.Encode(), []byte(frame)...))
			}
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	client := NewClient("127.0.0.1", port, "admin", "")
	client.mcuTelemetryTimeout = 50 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, client.Connect(ctx))
	defer func() { _ = client.Close() }()

	require.NoError(t, client.SetLightState(true))
	cfg := client.GetLastMCUConfig()
	require.NotNil(t, cfg)
	assert.Equal(t, MCUModeContinuous, cfg.Mode)

	require.NoError(t, client.SetLightState(false))
	cfg = client.GetLastMCUConfig()
	require.NotNil(t, cfg)
	assert.Equal(t, MCUModeSensorAuto, cfg.Mode)

	require.NoError(t, client.SetLightState(true))
	cfg = client.GetLastMCUConfig()
	require.NotNil(t, cfg)
	assert.Equal(t, MCUModeContinuous, cfg.Mode)

	require.NoError(t, client.SetLightMode("aus"))
	cfg = client.GetLastMCUConfig()
	require.NotNil(t, cfg)
	assert.Equal(t, MCUModeOff, cfg.Mode)

	require.NoError(t, client.SetLightMode("sensor"))
	cfg = client.GetLastMCUConfig()
	require.NotNil(t, cfg)
	assert.Equal(t, MCUModeSensorAuto, cfg.Mode)

	cmdsMu.Lock()
	defer cmdsMu.Unlock()
	assert.Equal(t, []string{"BMdU", "BFbU", "BMbU", "BFbU", "BMdU", "BFbU", "BMaU", "BFbU", "BMbU", "BFbU"}, receivedCmds)
}

func TestClient_SetLightModeRetriesWhenMCUIgnoresFirstCommand(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()

	var bmbCount atomic.Int32

	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		mcuMode := byte('d')

		for {
			hdrBuf := make([]byte, HeaderLength)
			if _, readErr := io.ReadFull(conn, hdrBuf); readErr != nil {
				return
			}
			hdr, decErr := DecodeHeader(hdrBuf)
			if decErr != nil {
				return
			}
			payload := make([]byte, hdr.DataLength)
			if _, readErr := io.ReadFull(conn, payload); readErr != nil {
				return
			}
			clean := strings.TrimRight(string(payload), "\x00\r\n ")

			var respMsgID uint16
			var respPayload []byte
			switch hdr.MsgID {
			case MsgMonitorClaimReq:
				respMsgID = MsgMonitorClaimResp
				respPayload = []byte(`{"Ret":100,"LoginEncryptionType":{"MD5":true,"NONE":true,"RSA":false}}`)
			case MsgLoginReq:
				respMsgID = MsgLoginResp
				respPayload = []byte(`{"Ret":100,"SessionID":"0x00000042"}`)
			case MsgTransStartReq:
				respMsgID = MsgTransStartResp
				respPayload = []byte(`{"Name":"OPTrans","Ret":100}`)
			case MsgTransSendData:
				respMsgID = MsgTransSendResp
				respPayload = []byte(`{"Name":"OPTrans","Ret":100}`)
				if clean == "BMbU" && bmbCount.Add(1) >= 2 {
					mcuMode = 'b'
				}
			default:
				respMsgID = hdr.MsgID + 1
				respPayload = []byte(`{"Ret":100}`)
			}

			respTerm := append(respPayload, 0x00)
			rHdr := Header{
				Magic:      HeaderMagic,
				SessionID:  0x42,
				Sequence:   hdr.Sequence,
				MsgID:      respMsgID,
				DataLength: uint32(len(respTerm)),
			}
			_, _ = conn.Write(append(rHdr.Encode(), respTerm...))

			if hdr.MsgID == MsgTransSendData && clean == "BFbU" {
				frame := fmt.Sprintf("Bkbw%czaqazoU\x00", mcuMode)
				tHdr := Header{
					Magic:      HeaderMagic,
					SessionID:  0x42,
					Sequence:   hdr.Sequence + 1,
					MsgID:      MsgTransSerialData,
					DataLength: uint32(len(frame)),
				}
				_, _ = conn.Write(append(tHdr.Encode(), []byte(frame)...))
			}
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	client := NewClient("127.0.0.1", port, "admin", "")
	client.mcuTelemetryTimeout = 50 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, client.Connect(ctx))
	defer func() { _ = client.Close() }()

	require.NoError(t, client.SetLightState(false))
	cfg := client.GetLastMCUConfig()
	require.NotNil(t, cfg)
	assert.Equal(t, MCUModeSensorAuto, cfg.Mode)
	assert.Equal(t, int32(2), bmbCount.Load())
}

func TestClient_SerialTransResetOnSocketError(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()

	var transStarts atomic.Int32
	var connNum atomic.Int32

	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			n := connNum.Add(1)
			go func(c net.Conn, id int32) {
				defer func() { _ = c.Close() }()
				for {
					hdrBuf := make([]byte, HeaderLength)
					if _, readErr := io.ReadFull(c, hdrBuf); readErr != nil {
						return
					}
					hdr, decErr := DecodeHeader(hdrBuf)
					if decErr != nil {
						return
					}
					payload := make([]byte, hdr.DataLength)
					if _, readErr := io.ReadFull(c, payload); readErr != nil {
						return
					}

					if id == 1 && hdr.MsgID == MsgTransSendData {
						return
					}

					var respMsgID uint16
					var respPayload []byte
					switch hdr.MsgID {
					case MsgMonitorClaimReq:
						respMsgID = MsgMonitorClaimResp
						respPayload = []byte(`{"Ret":100,"LoginEncryptionType":{"MD5":true,"NONE":true,"RSA":false}}`)
					case MsgLoginReq:
						respMsgID = MsgLoginResp
						respPayload = []byte(`{"Ret":100,"SessionID":"0x00000042"}`)
					case MsgTransStartReq:
						transStarts.Add(1)
						respMsgID = MsgTransStartResp
						respPayload = []byte(`{"Name":"OPTrans","Ret":100}`)
					default:
						respMsgID = hdr.MsgID + 1
						respPayload = []byte(`{"Ret":100}`)
					}
					respTerm := append(respPayload, 0x00)
					rHdr := Header{
						Magic:      HeaderMagic,
						SessionID:  0x42,
						Sequence:   hdr.Sequence,
						MsgID:      respMsgID,
						DataLength: uint32(len(respTerm)),
					}
					_, _ = c.Write(append(rHdr.Encode(), respTerm...))
				}
			}(conn, n)
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	client := NewClient("127.0.0.1", port, "admin", "")
	client.mcuTelemetryTimeout = 50 * time.Millisecond
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	require.NoError(t, client.Connect(ctx))
	assert.Equal(t, int32(1), transStarts.Load())

	err = client.SendMCUCommand("BMdU")
	require.Error(t, err)
	assert.False(t, client.IsLoggedIn())

	require.NoError(t, client.Connect(ctx))
	assert.Equal(t, int32(2), transStarts.Load())
}

func TestClient_SofiaDeviceStatusAndSettings(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = ln.Close() }()

	var stateMu sync.Mutex
	volume := 70
	osdBlend := true
	osdPos := []int{5166, 512, 255, 24}
	motionEnable := true
	voiceEnable := false
	beepEnable := false
	recordEnable := true
	recordMode := "ConfigRecord"
	var rebootCalled atomic.Bool

	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		for {
			hdrBuf := make([]byte, HeaderLength)
			if _, readErr := io.ReadFull(conn, hdrBuf); readErr != nil {
				return
			}
			hdr, decErr := DecodeHeader(hdrBuf)
			if decErr != nil {
				return
			}
			payload := make([]byte, hdr.DataLength)
			if _, readErr := io.ReadFull(conn, payload); readErr != nil {
				return
			}
			clean := bytes.TrimRight(payload, "\x00\r\n ")

			var req map[string]interface{}
			_ = json.Unmarshal(clean, &req)
			name, _ := req["Name"].(string)

			var respMsgID uint16
			var respObj map[string]interface{}

			stateMu.Lock()
			switch hdr.MsgID {
			case MsgMonitorClaimReq:
				respMsgID = MsgMonitorClaimResp
				respObj = map[string]interface{}{
					"Ret":                 100,
					"LoginEncryptionType": map[string]bool{"MD5": true, "NONE": true, "RSA": false},
				}
			case MsgLoginReq:
				respMsgID = MsgLoginResp
				respObj = map[string]interface{}{"Ret": 100, "SessionID": "0x00000042"}
			case MsgSysManagerReq:
				respMsgID = MsgSysManagerResp
				switch name {
				case "SystemInfo":
					respObj = map[string]interface{}{
						"Name": "SystemInfo",
						"Ret":  100,
						"SystemInfo": map[string]interface{}{
							"SerialNo":        "00b48293bca93acc",
							"SoftWareVersion": "V4.03.R12.F9552520.10002.040109.0000000",
						},
					}
				case "StorageInfo":
					respObj = map[string]interface{}{
						"Name": "StorageInfo",
						"Ret":  100,
						"StorageInfo": []map[string]interface{}{
							{
								"Partition": []map[string]interface{}{
									{
										"DirverType":  0,
										"IsCurrent":   true,
										"Status":      0,
										"TotalSpace":  "0x0001D8FA",
										"RemainSpace": "0x00017244",
									},
								},
							},
						},
					}
				default:
					respObj = map[string]interface{}{"Ret": 100}
				}
			case MsgConfigGetReq:
				respMsgID = MsgConfigGetResp
				switch name {
				case "fVideo.Volume.[0]":
					respObj = map[string]interface{}{
						"Name": name,
						"Ret":  100,
						name: map[string]interface{}{
							"AudioMode":   "Single",
							"LeftVolume":  volume,
							"RightVolume": volume,
						},
					}
				case "AVEnc.VideoWidget.[0]":
					respObj = map[string]interface{}{
						"Name": name,
						"Ret":  100,
						name: map[string]interface{}{
							"TimeTitleAttribute": map[string]interface{}{
								"EncodeBlend":  osdBlend,
								"PreviewBlend": osdBlend,
								"RelativePos":  osdPos,
							},
						},
					}
				case "Detect.MotionDetect.[0]":
					respObj = map[string]interface{}{
						"Name": name,
						"Ret":  100,
						name: map[string]interface{}{
							"Enable": motionEnable,
							"EventHandler": map[string]interface{}{
								"VoiceEnable":  voiceEnable,
								"BeepEnable":   beepEnable,
								"RecordEnable": recordEnable,
							},
						},
					}
				case "Record.[0]":
					respObj = map[string]interface{}{
						"Name": name,
						"Ret":  100,
						name: map[string]interface{}{
							"RecordMode": recordMode,
						},
					}
				default:
					respObj = map[string]interface{}{"Ret": 100}
				}
			case MsgConfigSetReq:
				respMsgID = MsgConfigSetResp
				respObj = map[string]interface{}{"Name": name, "Ret": 100}
				if cfgObj, ok := req[name].(map[string]interface{}); ok {
					switch name {
					case "fVideo.Volume.[0]":
						if v, ok := jsonNumberToInt(cfgObj["LeftVolume"]); ok {
							volume = v
						}
					case "AVEnc.VideoWidget.[0]":
						if ta, ok := cfgObj["TimeTitleAttribute"].(map[string]interface{}); ok {
							osdBlend, _ = ta["EncodeBlend"].(bool)
							if rp, ok := ta["RelativePos"].([]interface{}); ok && len(rp) >= 4 {
								x, _ := jsonNumberToInt(rp[0])
								y, _ := jsonNumberToInt(rp[1])
								w, _ := jsonNumberToInt(rp[2])
								h, _ := jsonNumberToInt(rp[3])
								osdPos = []int{x, y, w, h}
							}
						}
					case "Detect.MotionDetect.[0]":
						if en, ok := cfgObj["Enable"].(bool); ok {
							motionEnable = en
						}
						if eh, ok := cfgObj["EventHandler"].(map[string]interface{}); ok {
							if ve, ok := eh["VoiceEnable"].(bool); ok {
								voiceEnable = ve
							}
							if be, ok := eh["BeepEnable"].(bool); ok {
								beepEnable = be
							}
							if re, ok := eh["RecordEnable"].(bool); ok {
								recordEnable = re
							}
						}
					case "Record.[0]":
						if rm, ok := cfgObj["RecordMode"].(string); ok {
							recordMode = rm
						}
					}
				}
			case MsgTimeSettingReq:
				respMsgID = MsgTimeSettingResp
				if name == "OPMachine" {
					rebootCalled.Store(true)
				}
				respObj = map[string]interface{}{"Name": name, "Ret": 100}
			default:
				respMsgID = hdr.MsgID + 1
				respObj = map[string]interface{}{"Ret": 100}
			}
			stateMu.Unlock()

			respBytes, _ := json.Marshal(respObj)
			respTerm := append(respBytes, 0x00)
			rHdr := Header{
				Magic:      HeaderMagic,
				SessionID:  0x42,
				Sequence:   hdr.Sequence,
				MsgID:      respMsgID,
				DataLength: uint32(len(respTerm)),
			}
			_, _ = conn.Write(append(rHdr.Encode(), respTerm...))
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	bus := events.NewBus()
	d := NewDriver("127.0.0.1", "admin", "", "1080p", nil, bus)
	d.client.addr = fmt.Sprintf("127.0.0.1:%d", port)
	defer func() { _ = d.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, d.client.Connect(ctx))

	st, err := d.client.QueryDeviceStatus()
	require.NoError(t, err)
	assert.Equal(t, "V4.03.R12.F9552520.10002.040109.0000000", st.FirmwareVer)
	assert.Equal(t, 121082, st.SDTotalMB)
	assert.Equal(t, 94788, st.SDFreeMB)
	assert.Equal(t, "ok", st.SDStatus)
	assert.Equal(t, 70, st.SpeakerVolume)
	assert.Equal(t, OSDTopRight, st.OSDPosition)
	assert.Equal(t, "ai", st.DetectMode)
	assert.Equal(t, RecordModeCameraOrPIR, st.RecordMode)
	assert.True(t, st.SirenKnown)
	assert.False(t, st.SirenEnabled)

	d.applySofiaDeviceStatus(st)
	assert.Equal(t, 0, bus.GetStatus().SirenEnabled)

	require.NoError(t, d.SetSpeakerVolume(45))
	assert.Equal(t, 45, bus.GetStatus().SpeakerVolume)

	require.NoError(t, d.SetTimestampPosition(OSDBottomLeft))
	assert.Equal(t, OSDBottomLeft, bus.GetStatus().OSDPosition)

	require.NoError(t, d.SetTimestampPosition(OSDOff))
	assert.Equal(t, OSDOff, bus.GetStatus().OSDPosition)

	require.NoError(t, d.SetDetectMode("off"))
	assert.Equal(t, "off", bus.GetStatus().DetectMode)

	require.NoError(t, d.SetRecordMode(RecordModeNone))
	assert.Equal(t, RecordModeNone, bus.GetStatus().RecordMode)

	require.NoError(t, d.SetSiren(true))
	assert.Equal(t, 1, bus.GetStatus().SirenEnabled)
	stAfter, err := d.client.QueryDeviceStatus()
	require.NoError(t, err)
	assert.Equal(t, 45, stAfter.SpeakerVolume)
	assert.Equal(t, OSDOff, stAfter.OSDPosition)
	assert.Equal(t, "off", stAfter.DetectMode)
	assert.Equal(t, RecordModeNone, stAfter.RecordMode)
	assert.True(t, stAfter.SirenKnown)
	assert.True(t, stAfter.SirenEnabled)

	require.NoError(t, d.Reboot())
	assert.True(t, rebootCalled.Load())
}

func sofiaMockWriteJSON(conn net.Conn, hdr Header, msgID uint16, obj map[string]interface{}) {
	respBytes, _ := json.Marshal(obj)
	respTerm := append(respBytes, 0x00)
	rHdr := Header{
		Magic:      HeaderMagic,
		SessionID:  0x42,
		Sequence:   hdr.Sequence,
		MsgID:      msgID,
		DataLength: uint32(len(respTerm)),
	}
	_, _ = conn.Write(append(rHdr.Encode(), respTerm...))
}

func sofiaMockWriteTelemetry(conn net.Conn, seq uint32, mode byte) {
	frame := fmt.Sprintf("Bkbw%czaqazoU\x00", mode)
	tHdr := Header{
		Magic:      HeaderMagic,
		SessionID:  0x42,
		Sequence:   seq,
		MsgID:      MsgTransSerialData,
		DataLength: uint32(len(frame)),
	}
	_, _ = conn.Write(append(tHdr.Encode(), []byte(frame)...))
}

func sofiaMockReadPacket(conn net.Conn) (Header, map[string]interface{}, string, error) {
	hdrBuf := make([]byte, HeaderLength)
	if _, err := io.ReadFull(conn, hdrBuf); err != nil {
		return Header{}, nil, "", err
	}
	hdr, err := DecodeHeader(hdrBuf)
	if err != nil {
		return Header{}, nil, "", err
	}
	payload := make([]byte, hdr.DataLength)
	if _, err := io.ReadFull(conn, payload); err != nil {
		return Header{}, nil, "", err
	}
	clean := strings.TrimRight(string(payload), "\x00\r\n ")
	var req map[string]interface{}
	_ = json.Unmarshal([]byte(clean), &req)
	return *hdr, req, clean, nil
}

// startMockSofiaServer starts a single-connection mock Sofia server that handles
// standard claim/login/OPTrans handshake packets and delegates all other packets to
// handler. Returning false from handler closes the connection immediately.
func startMockSofiaServer(t *testing.T, handler func(conn net.Conn, hdr Header, req map[string]interface{}, clean string) bool) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		for {
			hdr, req, clean, readErr := sofiaMockReadPacket(conn)
			if readErr != nil {
				return
			}
			switch hdr.MsgID {
			case MsgMonitorClaimReq:
				sofiaMockWriteJSON(conn, hdr, MsgMonitorClaimResp, map[string]interface{}{
					"Ret":                 100,
					"LoginEncryptionType": map[string]bool{"MD5": true, "NONE": true, "RSA": false},
				})
			case MsgLoginReq:
				sofiaMockWriteJSON(conn, hdr, MsgLoginResp, map[string]interface{}{
					"Ret": 100, "SessionID": "0x00000042",
				})
			case MsgTransStartReq:
				sofiaMockWriteJSON(conn, hdr, MsgTransStartResp, map[string]interface{}{
					"Name": "OPTrans", "Ret": 100,
				})
			default:
				if handler != nil && !handler(conn, hdr, req, clean) {
					return
				}
			}
		}
	}()

	return ln.Addr().(*net.TCPAddr).Port
}

func TestClient_QueryDeviceStatusContinuesWhenVolumeUnsupported(t *testing.T) {
	t.Parallel()

	port := startMockSofiaServer(t, func(conn net.Conn, hdr Header, req map[string]interface{}, _ string) bool {
		name, _ := req["Name"].(string)
		switch hdr.MsgID {
		case MsgConfigGetReq:
			switch name {
			case "fVideo.Volume.[0]", "fVideo.Volume":
				sofiaMockWriteJSON(conn, hdr, MsgConfigGetResp, map[string]interface{}{"Name": name, "Ret": 607})
			case "AVEnc.VideoWidget.[0]":
				sofiaMockWriteJSON(conn, hdr, MsgConfigGetResp, map[string]interface{}{
					"Name": name,
					"Ret":  100,
					name: map[string]interface{}{
						"TimeTitleAttribute": map[string]interface{}{
							"EncodeBlend": true,
							"RelativePos": []int{512, 512, 255, 24},
						},
					},
				})
			case "Detect.MotionDetect.[0]":
				sofiaMockWriteJSON(conn, hdr, MsgConfigGetResp, map[string]interface{}{
					"Name": name,
					"Ret":  100,
					name: map[string]interface{}{
						"Enable": true,
						"EventHandler": map[string]interface{}{
							"VoiceEnable": true,
							"BeepEnable":  false,
						},
					},
				})
			case "Record.[0]":
				sofiaMockWriteJSON(conn, hdr, MsgConfigGetResp, map[string]interface{}{
					"Name": name,
					"Ret":  100,
					name:   map[string]interface{}{"RecordMode": "ConfigRecord"},
				})
			default:
				sofiaMockWriteJSON(conn, hdr, MsgConfigGetResp, map[string]interface{}{"Ret": 100})
			}
		case MsgSysManagerReq:
			switch name {
			case "SystemInfo":
				sofiaMockWriteJSON(conn, hdr, MsgSysManagerResp, map[string]interface{}{
					"Name":       "SystemInfo",
					"Ret":        100,
					"SystemInfo": map[string]interface{}{"SoftWareVersion": "V4.03.R12.TEST"},
				})
			case "StorageInfo":
				sofiaMockWriteJSON(conn, hdr, MsgSysManagerResp, map[string]interface{}{
					"Name": "StorageInfo",
					"Ret":  100,
					"StorageInfo": []map[string]interface{}{
						{
							"Partition": []map[string]interface{}{
								{
									"DirverType":  0,
									"Status":      0,
									"TotalSpace":  "0x00008000",
									"RemainSpace": "0x00004000",
								},
							},
						},
					},
				})
			default:
				sofiaMockWriteJSON(conn, hdr, MsgSysManagerResp, map[string]interface{}{"Ret": 100})
			}
		default:
			sofiaMockWriteJSON(conn, hdr, hdr.MsgID+1, map[string]interface{}{"Ret": 100})
		}
		return true
	})

	client := NewClient("127.0.0.1", port, "admin", "")
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, client.Connect(ctx))

	st, err := client.QueryDeviceStatus()
	require.NoError(t, err)
	assert.Equal(t, -1, st.SpeakerVolume)
	assert.Equal(t, OSDTopLeft, st.OSDPosition)
	assert.Equal(t, "ai", st.DetectMode)
	assert.Equal(t, RecordModeCameraOrPIR, st.RecordMode)
	assert.Equal(t, "V4.03.R12.TEST", st.FirmwareVer)
	assert.Equal(t, 0x8000, st.SDTotalMB)
	assert.Equal(t, 0x4000, st.SDFreeMB)
	assert.Equal(t, "ok", st.SDStatus)
	assert.True(t, st.SirenKnown)
	assert.True(t, st.SirenEnabled)
}

func TestClient_QueryDeviceStatusAbortsOnDisconnect(t *testing.T) {
	t.Parallel()

	var queriedNamesMu sync.Mutex
	var queriedNames []string

	port := startMockSofiaServer(t, func(conn net.Conn, hdr Header, req map[string]interface{}, _ string) bool {
		name, _ := req["Name"].(string)
		if hdr.MsgID == MsgConfigGetReq || hdr.MsgID == MsgSysManagerReq {
			queriedNamesMu.Lock()
			queriedNames = append(queriedNames, name)
			queriedNamesMu.Unlock()
			if name == "fVideo.Volume.[0]" {
				// Simulate TCP connection drop mid-QueryDeviceStatus.
				return false
			}
		}
		sofiaMockWriteJSON(conn, hdr, hdr.MsgID+1, map[string]interface{}{"Ret": 100})
		return true
	})

	client := NewClient("127.0.0.1", port, "admin", "")
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, client.Connect(ctx))

	_, err := client.QueryDeviceStatus()
	require.Error(t, err)

	queriedNamesMu.Lock()
	defer queriedNamesMu.Unlock()
	assert.Equal(t, []string{"fVideo.Volume.[0]"}, queriedNames)
}

func TestClient_QueryStorageInfoPrefersDriverTypeZero(t *testing.T) {
	t.Parallel()

	port := startMockSofiaServer(t, func(conn net.Conn, hdr Header, req map[string]interface{}, _ string) bool {
		name, _ := req["Name"].(string)
		switch hdr.MsgID {
		case MsgSysManagerReq:
			if name == "StorageInfo" {
				sofiaMockWriteJSON(conn, hdr, MsgSysManagerResp, map[string]interface{}{
					"Name": "StorageInfo",
					"Ret":  100,
					"StorageInfo": []map[string]interface{}{
						{
							"Partition": []map[string]interface{}{
								{"DirverType": 1, "Status": 0, "TotalSpace": "200000", "RemainSpace": "150000"},
								{"DirverType": 0, "Status": 0, "TotalSpace": "64000", "RemainSpace": "32000"},
								{"DirverType": 0, "Status": 0, "TotalSpace": "128000", "RemainSpace": "64000"},
							},
						},
					},
				})
			} else {
				sofiaMockWriteJSON(conn, hdr, MsgSysManagerResp, map[string]interface{}{"Ret": 607})
			}
		case MsgConfigGetReq:
			sofiaMockWriteJSON(conn, hdr, MsgConfigGetResp, map[string]interface{}{"Ret": 607})
		default:
			sofiaMockWriteJSON(conn, hdr, hdr.MsgID+1, map[string]interface{}{"Ret": 100})
		}
		return true
	})

	client := NewClient("127.0.0.1", port, "admin", "")
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, client.Connect(ctx))

	st, err := client.QueryDeviceStatus()
	require.NoError(t, err)
	assert.Equal(t, 128000, st.SDTotalMB)
	assert.Equal(t, 64000, st.SDFreeMB)
	assert.Equal(t, "ok", st.SDStatus)
}

func TestClient_SetLightModeErrorsWhenMCUIgnoresRetry(t *testing.T) {
	t.Parallel()

	var bmbCount atomic.Int32
	port := startMockSofiaServer(t, func(conn net.Conn, hdr Header, _ map[string]interface{}, clean string) bool {
		if hdr.MsgID == MsgTransSendData {
			if clean == "BMbU" {
				bmbCount.Add(1)
			}
			sofiaMockWriteJSON(conn, hdr, MsgTransSendResp, map[string]interface{}{"Name": "OPTrans", "Ret": 100})
			if clean == "BFbU" {
				sofiaMockWriteTelemetry(conn, hdr.Sequence+1, 'd') // stays in continuous light
			}
			return true
		}
		sofiaMockWriteJSON(conn, hdr, hdr.MsgID+1, map[string]interface{}{"Ret": 100})
		return true
	})

	bus := events.NewBus()
	d := NewDriver("127.0.0.1", "admin", "", "1080p", nil, bus)
	d.client.addr = fmt.Sprintf("127.0.0.1:%d", port)
	d.client.mcuTelemetryTimeout = 50 * time.Millisecond
	defer func() { _ = d.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, d.client.Connect(ctx))

	// Seed continuous light state via driver before triggering a rejected mode change.
	require.NoError(t, d.SetLampMode("on"))
	assert.Equal(t, 1, bus.GetStatus().LampMode)

	err := d.SetLampMode("off")
	require.Error(t, err)
	assert.Equal(t, int32(2), bmbCount.Load())

	cfg := d.client.GetLastMCUConfig()
	require.NotNil(t, cfg)
	assert.Equal(t, MCUModeContinuous, cfg.Mode)
	assert.Equal(t, 1, bus.GetStatus().LampMode)
}

func TestDriver_SetLampModeNotOverwrittenByDelayedRetryTelemetry(t *testing.T) {
	t.Parallel()

	var bmbCount atomic.Int32
	mcuMode := byte('d')
	secondSyncSent := make(chan struct{})
	var secondSyncOnce sync.Once

	port := startMockSofiaServer(t, func(conn net.Conn, hdr Header, _ map[string]interface{}, clean string) bool {
		if hdr.MsgID == MsgTransSendData {
			if clean == "BMbU" && bmbCount.Add(1) >= 2 {
				mcuMode = 'b'
			}
			sofiaMockWriteJSON(conn, hdr, MsgTransSendResp, map[string]interface{}{"Name": "OPTrans", "Ret": 100})
			if clean == "BFbU" {
				sofiaMockWriteTelemetry(conn, hdr.Sequence+1, mcuMode)
				if mcuMode == 'b' {
					secondSyncOnce.Do(func() { close(secondSyncSent) })
				}
			}
			return true
		}
		sofiaMockWriteJSON(conn, hdr, hdr.MsgID+1, map[string]interface{}{"Ret": 100})
		return true
	})

	bus := events.NewBus()
	d := NewDriver("127.0.0.1", "admin", "", "1080p", nil, bus)
	d.client.addr = fmt.Sprintf("127.0.0.1:%d", port)
	d.client.mcuTelemetryTimeout = 50 * time.Millisecond
	defer func() { _ = d.Close() }()

	// Stall the stale 'd' telemetry callback until the retry's 'b' telemetry has been
	// sent by the mock, ensuring the delayed stale callback cannot overwrite LampMode.
	firstFrameEntered := make(chan struct{})
	releaseFirstFrame := make(chan struct{})
	var firstOnce sync.Once
	d.client.SetOnTelemetry(func(cfg *MCUConfig) {
		if cfg.Mode == MCUModeContinuous {
			firstOnce.Do(func() {
				close(firstFrameEntered)
				<-releaseFirstFrame
			})
		}
		d.applyMCUConfig(cfg)
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, d.client.Connect(ctx))

	doneCh := make(chan error, 1)
	go func() {
		doneCh <- d.SetLampMode("off")
	}()

	select {
	case <-firstFrameEntered:
	case <-time.After(3 * time.Second):
		close(releaseFirstFrame)
		t.Fatal("timed out waiting for stale telemetry callback")
	}

	select {
	case <-secondSyncSent:
		close(releaseFirstFrame)
	case <-time.After(3 * time.Second):
		close(releaseFirstFrame)
		t.Fatal("timed out waiting for retry telemetry frame")
	}

	require.NoError(t, <-doneCh)
	assert.Equal(t, 2, bus.GetStatus().LampMode)
}
