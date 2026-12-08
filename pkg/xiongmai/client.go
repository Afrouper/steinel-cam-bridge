package xiongmai

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Afrouper/steinel-cam-bridge/pkg/logger"
)

// Client manages the TCP control connection to a Xiongmai/Steinel L 620 CAM on port 34567.
type Client struct {
	addr                string
	user                string
	password            string
	effectivePassword   string
	communicateKey      []byte
	dataEncryptionAES   bool
	notEncryptMsgIDs    map[uint16]bool
	conn                net.Conn
	demux               *controlDemux
	sessionID           uint32
	sequence            uint32
	mu                  sync.Mutex
	pushMu              sync.Mutex // leaf lock guarding telemetryBuf, lastMCUConfig, telemetryNotify, onTelemetry, onAlarm
	isLoggedIn          bool
	serialTransActive   bool
	lastMCUConfig       *MCUConfig
	telemetryBuf        string
	telemetryNotify     chan struct{}
	videoFPS            int
	videoResolution     string
	videoCompression    string
	extraCompression    string
	extraFPS            int
	extraResolution     string
	onTelemetry         func(*MCUConfig)
	onAlarm             func(event string, isStart bool)
	mcuTelemetryTimeout time.Duration
	telemetrySeq        atomic.Uint64
	telemetryMu         sync.Mutex // lock order: telemetryMu -> c.mu -> c.pushMu
	appliedTelemetrySeq uint64     // guarded by telemetryMu
	closeMu             sync.Mutex
	closeChan           chan struct{}
	closed              atomic.Bool
}

const (
	defaultMCUTelemetryTimeout = 600 * time.Millisecond
)

// defaultNotEncryptMsgIDs lists messages exempted from payload encryption
// according to Xiongmai / JFTech NetIP specification (CProtocolNetIP).
var defaultNotEncryptMsgIDs = map[uint16]bool{
	MsgLoginReq:         true, // 1000
	MsgLoginResp:        true, // 1001
	MsgLogoutReq:        true, // 1008
	MsgLogoutResp:       true, // 1009
	MsgAlarmReq:         true, // 1500
	MsgAlarmResp:        true, // 1501
	MsgMonitorClaimReq:  true, // 1413
	MsgMonitorClaimResp: true, // 1414
	MsgPlayData:         true, // 1422
	MsgPlayEOF:          true, // 1423
	MsgPlayClaimReq:     true, // 1424
	MsgPlayClaimResp:    true, // 1425
	MsgPlayClaimData:    true, // 1426
	MsgTalkAudioData:    true, // 1432
	MsgTalkClaimV2Req:   true, // 1434
	MsgTalkClaimV2Resp:  true, // 1435
	MsgSearchDeviceReq:  true, // 1530
	MsgSearchDeviceResp: true, // 1531
	MsgTransRecvData:    true, // 1580
	MsgTransSerialData:  true, // 1582
}

func (c *Client) initNotEncryptMsgIDs(ids []int) {
	c.notEncryptMsgIDs = make(map[uint16]bool)
	for k, v := range defaultNotEncryptMsgIDs {
		c.notEncryptMsgIDs[k] = v
	}
	for _, id := range ids {
		if id > 0 && id <= 65535 {
			c.notEncryptMsgIDs[uint16(id)] = true
		}
	}
}

func (c *Client) shouldEncrypt(msgID uint16) bool {
	if !c.dataEncryptionAES || len(c.communicateKey) != 16 {
		return false
	}
	// MsgMonitorStartReq (1410) and MsgKeepAliveReq (1006) must ALWAYS be encrypted
	// when communicateKey is active, even if the camera omits or misreports NotEncryptMsgID.
	if msgID == MsgMonitorStartReq || msgID == MsgKeepAliveReq {
		return true
	}
	if c.notEncryptMsgIDs == nil {
		return !defaultNotEncryptMsgIDs[msgID]
	}
	return !c.notEncryptMsgIDs[msgID]
}

// NewClient creates a new Xiongmai Sofia protocol client.
func NewClient(cameraIP string, port int, user, password string) *Client {
	if port <= 0 {
		port = DefaultPort
	}
	if user == "" {
		user = "admin"
	}
	return &Client{
		addr:              fmt.Sprintf("%s:%d", cameraIP, port),
		user:              user,
		password:          password,
		effectivePassword: password,
		telemetryNotify:   make(chan struct{}),
		closeChan:         make(chan struct{}),
	}
}

// GetEffectivePassword returns the actual working password discovered during login.
func (c *Client) GetEffectivePassword() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.effectivePassword
}

// SetOnTelemetry registers a callback invoked when new MCU telemetry is pushed (MsgID 1582).
func (c *Client) SetOnTelemetry(fn func(*MCUConfig)) {
	c.pushMu.Lock()
	defer c.pushMu.Unlock()
	c.onTelemetry = fn
}

// SetOnAlarm registers a callback invoked when motion or alarm events are pushed (MsgID 1500).
func (c *Client) SetOnAlarm(fn func(event string, isStart bool)) {
	c.pushMu.Lock()
	defer c.pushMu.Unlock()
	c.onAlarm = fn
}

// GetLastMCUConfig returns a defensive copy of the most recently received MCU configuration frame.
func (c *Client) GetLastMCUConfig() *MCUConfig {
	c.pushMu.Lock()
	defer c.pushMu.Unlock()
	if c.lastMCUConfig == nil {
		return nil
	}
	cp := *c.lastMCUConfig
	return &cp
}

// Connect dials the camera and performs the Sofia login handshake.
func (c *Client) Connect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.isLoggedIn = false
	c.serialTransActive = false
	c.dataEncryptionAES = false
	c.communicateKey = nil
	c.notEncryptMsgIDs = nil
	c.clearTelemetryBuf()
	c.sessionID = 0
	c.sequence = 0

	logger.Trace("Xiongmai", "🔌 Dialing camera TCP control port on %s...", c.addr)
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return fmt.Errorf("failed to connect to camera on %s: %w", c.addr, err)
	}
	c.attachDemuxLocked(conn)
	c.closed.Store(false)
	c.closeMu.Lock()
	c.closeChan = make(chan struct{})
	c.closeMu.Unlock()
	logger.Trace("Xiongmai", "🔌 TCP socket connected to %s, starting login handshake", c.addr)

	// Step 1: Login
	if err := c.loginLocked(); err != nil {
		c.resetConnLocked()
		return fmt.Errorf("xiongmai login failed: %w", err)
	}

	if c.isLoggedIn {
		logger.Info("Xiongmai", "✅ Successfully connected and authenticated on %s (SessionID: 0x%08X)", c.addr, c.sessionID)
	} else {
		logger.Info("Xiongmai", "📡 TCP connection active on %s in Resilient Streaming Mode (SessionID: 0x%08X)", c.addr, c.sessionID)
	}

	return nil
}

// computeMD5 returns the 16-byte MD5 digest for data using hash.Hash streaming.
// Mandated by legacy Xiongmai camera firmware protocol specification.
func computeMD5(data []byte) [16]byte {
	//nolint:gosec // Required by Xiongmai hardware protocol specification
	h := md5.New()
	_, _ = h.Write(data)
	var out [16]byte
	copy(out[:], h.Sum(nil))
	return out
}

// computeMD5Hex returns the 32-character lowercase hex MD5 string for data.
// Mandated by legacy Xiongmai camera firmware protocol specification.
func computeMD5Hex(data []byte) string {
	//nolint:gosec // Required by Xiongmai hardware protocol specification
	h := md5.New()
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// HashPassword generates the 8-character Sofia password hash used by Xiongmai DVR-IP / Sofia daemons.
// The algorithm computes the MD5 digest of the plaintext password, processes byte pairs with modulo 62 (0x3E),
// and maps each pair to the pseudo-base62 alphabet [0-9A-Za-z].
// Note: If secret is empty, an empty string is returned (standard for unauthenticated / default accounts).
//
// CodeQL [go/weak-crypto-password-hashing] Mandated by legacy Xiongmai camera firmware protocol specification.
// CodeQL [go/weak-sensitive-data-hashing] Mandated by legacy Xiongmai camera firmware protocol specification.
// CodeQL [go/weak-crypto-algorithm] Mandated by legacy Xiongmai camera firmware protocol specification.
// lgtm [go/weak-crypto-password-hashing]
// lgtm [go/weak-sensitive-data-hashing]
func HashPassword(secret string) string {
	if secret == "" {
		return ""
	}
	digest := computeMD5([]byte(secret))

	var result strings.Builder
	result.Grow(8)
	for i := 0; i < 8; i++ {
		pairSum := int(digest[2*i]) + int(digest[2*i+1])
		pairMod := pairSum % 0x3E
		var charCode byte
		if pairMod <= 9 {
			charCode = byte(pairMod + 0x30) // '0'-'9'
		} else if pairMod <= 35 {
			charCode = byte(pairMod + 0x37) // 'A'-'Z'
		} else {
			charCode = byte(pairMod + 0x3D) // 'a'-'z'
		}
		result.WriteByte(charCode)
	}
	return result.String()
}

// HashMD5Hex generates the 32-character lowercase hex MD5 password digest mandated by Xiongmai / JFTech Sofia protocol.
//
// CodeQL [go/weak-crypto-password-hashing] Mandated by Xiongmai camera firmware protocol specification.
// CodeQL [go/weak-sensitive-data-hashing] Mandated by Xiongmai camera firmware protocol specification.
// CodeQL [go/weak-crypto-algorithm] Mandated by Xiongmai camera firmware protocol specification.
// lgtm [go/weak-crypto-password-hashing]
// lgtm [go/weak-sensitive-data-hashing]
func HashMD5Hex(raw string) string {
	if raw == "" {
		return ""
	}
	return computeMD5Hex([]byte(raw))
}

// HashDoubleMD5Hex generates the double-MD5 hex password digest (md5(md5(raw))) for Xiongmai Web/Cloud DVR-IP.
//
// CodeQL [go/weak-crypto-password-hashing] Mandated by Xiongmai camera firmware protocol specification.
// CodeQL [go/weak-sensitive-data-hashing] Mandated by Xiongmai camera firmware protocol specification.
// CodeQL [go/weak-crypto-algorithm] Mandated by Xiongmai camera firmware protocol specification.
// lgtm [go/weak-crypto-password-hashing]
// lgtm [go/weak-sensitive-data-hashing]
func HashDoubleMD5Hex(raw string) string {
	if raw == "" {
		return ""
	}
	first := HashMD5Hex(raw)
	return computeMD5Hex([]byte(first))
}

// formatLoginError returns a user-friendly error description for Xiongmai login return codes.
func formatLoginError(code int) string {
	switch code {
	case 100:
		return "success (code 100)"
	case 106:
		return fmt.Sprintf("invalid password (code %d: check 'camera_password')", code)
	case 124:
		return fmt.Sprintf("password encryption algorithm not supported (code %d: EE_ACCOUNT_PWD_ENCRYPT_ERROR / LOGIN_ENC_PWD_NOT_SUP)", code)
	case 125:
		return fmt.Sprintf("user does not exist (code %d: check 'camera_user')", code)
	case 126:
		return fmt.Sprintf("user account is locked (code %d: too many failed login attempts, wait 10 minutes or restart camera)", code)
	case 127:
		return fmt.Sprintf("maximum concurrent connections reached (code %d)", code)
	case 128:
		return fmt.Sprintf("permission denied (code %d)", code)
	case 129:
		return fmt.Sprintf("password format error (code %d: EE_ACCOUNT_PWD_FORMAT_ERROR)", code)
	default:
		return fmt.Sprintf("login rejected by camera with code %d", code)
	}
}

// passwordCandidate represents a login attempt variant.
type passwordCandidate struct {
	label       string
	user        string
	password    string
	encryptType string
	loginType   string
}

func (c *Client) getPasswordCandidates() []passwordCandidate {
	cleanUser := strings.TrimSpace(c.user)
	if cleanUser == "" {
		cleanUser = "admin"
	}
	cleanPwd := strings.TrimSpace(c.password)

	var candidates []passwordCandidate

	if cleanPwd != "" {
		sofiaHash := HashPassword(cleanPwd)

		// 1. Sofia 8-character Base62 MD5 Hash (Legacy Xiongmai / V4.02.R12 default)
		candidates = append(candidates,
			passwordCandidate{label: "Sofia 8-char hash (LoginType: DVRIP-Mobile)", user: cleanUser, password: sofiaHash, encryptType: "MD5", loginType: "DVRIP-Mobile"},
			passwordCandidate{label: "Sofia 8-char hash (no LoginType)", user: cleanUser, password: sofiaHash, encryptType: "MD5", loginType: ""},
		)

		// 2. Plaintext Password
		candidates = append(candidates,
			passwordCandidate{label: "Plaintext password (no LoginType)", user: cleanUser, password: cleanPwd, encryptType: "NONE", loginType: ""},
		)
	} else {
		// 3. Empty Password (Unconfigured / Factory-default accounts)
		candidates = append(candidates,
			passwordCandidate{label: "Empty password (no LoginType)", user: cleanUser, password: "", encryptType: "NONE", loginType: ""},
		)
	}

	return candidates
}

// MaskPassword returns a safely masked representation of a password for debug logging.
// In compliance with CWE-312, passwords are fully masked as asterisks with zero plaintext characters exposed.
func MaskPassword(pwd string) string {
	if pwd == "" {
		return "<empty>"
	}
	return strings.Repeat("*", len([]rune(pwd)))
}

// queryClaimLocked queries camera encryption and authentication capabilities via OPMonitor Claim (MsgID 1413).
func (c *Client) queryClaimLocked() (*MonitorClaimResp, error) {
	claimReq := MonitorClaimReq{
		Name: "OPMonitor",
		OPMonitor: MonitorClaimParam{
			Action: "Claim",
			Parameter: MonitorClaimParamDetails{
				Channel:    0,
				CombinMode: "CONNECT_ALL",
				StreamType: "Main",
				TransMode:  "TCP",
			},
		},
		SessionID: "0x000001869f",
	}

	payload, err := json.Marshal(claimReq)
	if err != nil {
		return nil, err
	}

	logger.Trace("Xiongmai", "-> Probing camera capabilities via OPMonitor Claim (MsgID 1413)")
	respData, respHdr, err := c.sendRawPacketWithHeaderLocked(MsgMonitorClaimReq, 0x01, 0x63, 0x0001869F, payload)
	if err != nil {
		return nil, fmt.Errorf("OPMonitor Claim request failed: %w", err)
	}
	if respHdr == nil || respHdr.MsgID != MsgMonitorClaimResp {
		return nil, fmt.Errorf("unexpected response MsgID %d (expected %d)", respHdr.MsgID, MsgMonitorClaimResp)
	}

	var claim MonitorClaimResp
	rawStr := strings.TrimSpace(string(respData))
	if strings.HasPrefix(rawStr, "{") {
		if err := json.Unmarshal([]byte(rawStr), &claim); err != nil {
			return nil, fmt.Errorf("failed to parse plain OPMonitor Claim response: %w", err)
		}
	} else {
		cipherBytes, err := base64.StdEncoding.DecodeString(rawStr)
		if err != nil {
			return nil, fmt.Errorf("failed to base64-decode OPMonitor Claim response: %w", err)
		}
		plainBytes, err := decryptAES128CBC([]byte(DefaultSofiaAESKey), cipherBytes)
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt OPMonitor Claim response: %w", err)
		}
		logger.Trace("Xiongmai", "🔐 Decrypted OPMonitor Claim response: %s", string(plainBytes))
		if err := json.Unmarshal(plainBytes, &claim); err != nil {
			return nil, fmt.Errorf("failed to unmarshal decrypted OPMonitor Claim response: %w", err)
		}
	}

	if claim.Ret != 100 && claim.Ret != 0 {
		return nil, fmt.Errorf("OPMonitor Claim returned code %d", claim.Ret)
	}

	return &claim, nil
}

// loginRSALocked performs RSA PKCS#1 v1.5 and AES-128-CBC encrypted authentication (mandated by V4.03.R12).
func (c *Client) loginRSALocked(claim *MonitorClaimResp) error {
	pubKey, err := parseRSAPublicKey(claim.PublicKey)
	if err != nil {
		return fmt.Errorf("invalid RSA public key from camera (%q): %w", claim.PublicKey, err)
	}

	commKeyStr, err := generateCommunicateKey()
	if err != nil {
		return fmt.Errorf("failed to generate communicate key: %w", err)
	}
	c.communicateKey = []byte(commKeyStr)

	cleanUser := strings.TrimSpace(c.user)
	if cleanUser == "" {
		cleanUser = "admin"
	}
	cleanPwd := strings.TrimSpace(c.password)

	encUserHex, err := encryptRSAPublicKey(pubKey, []byte(cleanUser))
	if err != nil {
		return fmt.Errorf("failed to encrypt username with RSA: %w", err)
	}
	encCommHex, err := encryptRSAPublicKey(pubKey, []byte(commKeyStr))
	if err != nil {
		return fmt.Errorf("failed to encrypt communicate key with RSA: %w", err)
	}

	type rsaCand struct {
		label          string
		val            string
		loginType      string
		plaintextOuter bool
	}
	var pwdCandidates []rsaCand
	if cleanPwd != "" {
		pwdCandidates = append(pwdCandidates,
			rsaCand{label: "Sofia 8-char hash (DVRIP-Xm030, plaintext)", val: HashPassword(cleanPwd), loginType: "DVRIP-Xm030", plaintextOuter: true},
			rsaCand{label: "Plaintext (DVRIP-Xm030, plaintext)", val: cleanPwd, loginType: "DVRIP-Xm030", plaintextOuter: true},
			rsaCand{label: "Sofia 8-char hash (DVRIP-FutureHome, AES outer)", val: HashPassword(cleanPwd), loginType: "DVRIP-FutureHome", plaintextOuter: false},
			rsaCand{label: "Standard 32-char Hex MD5 (lowercase)", val: HashMD5Hex(cleanPwd), loginType: "DVRIP-Xm030", plaintextOuter: true},
			rsaCand{label: "Standard 32-char Hex MD5 (uppercase)", val: strings.ToUpper(HashMD5Hex(cleanPwd)), loginType: "DVRIP-Xm030", plaintextOuter: true},
		)
	} else {
		pwdCandidates = append(pwdCandidates,
			rsaCand{label: "Empty password (DVRIP-Xm030, plaintext)", val: "", loginType: "DVRIP-Xm030", plaintextOuter: true},
			rsaCand{label: "Empty password (DVRIP-FutureHome, AES outer)", val: "", loginType: "DVRIP-FutureHome", plaintextOuter: false},
		)
	}

	var lastErr error
	for i, cand := range pwdCandidates {
		encPassHex, err := encryptRSAPublicKey(pubKey, []byte(cand.val))
		if err != nil {
			return fmt.Errorf("failed to encrypt password with RSA: %w", err)
		}

		loginReq := LoginReq{
			EncryptType:    "MD5",
			LoginType:      cand.loginType,
			UserName:       encUserHex,
			PassWord:       encPassHex,
			CommunicateKey: encCommHex,
			UserAgent:      "",
		}

		innerJSON, err := json.Marshal(loginReq)
		if err != nil {
			return err
		}

		var respData []byte
		var respHdr *Header
		if cand.plaintextOuter {
			logger.Trace("Xiongmai", "-> Sofia MsgID: %d (0x%04X), Seq: %d [RSA Candidate #%d/%d: %s (User: %s, LoginType: %s, Plaintext Outer)]",
				MsgLoginReq, MsgLoginReq, c.sequence+1, i+1, len(pwdCandidates), cand.label, cleanUser, cand.loginType)
			respData, respHdr, err = c.sendRawPacketWithHeaderLocked(MsgLoginReq, 0x00, 0x00, 0x00000000, innerJSON)
		} else {
			ciphertext, encErr := encryptAES128CBC([]byte(DefaultSofiaAESKey), innerJSON)
			if encErr != nil {
				return fmt.Errorf("failed to AES encrypt login payload: %w", encErr)
			}
			b64Payload := []byte(base64.StdEncoding.EncodeToString(ciphertext))
			logger.Trace("Xiongmai", "-> Sofia MsgID: %d (0x%04X), Seq: %d [RSA Candidate #%d/%d: %s (User: %s, LoginType: %s, AES Outer)]",
				MsgLoginReq, MsgLoginReq, c.sequence+1, i+1, len(pwdCandidates), cand.label, cleanUser, cand.loginType)
			respData, respHdr, err = c.sendRawPacketWithHeaderLocked(MsgLoginReq, 0x01, 0x63, 0x00000000, b64Payload)
		}
		if err != nil {
			return err
		}
		if respHdr != nil {
			logger.Trace("Xiongmai", "<- Sofia MsgID: %d (0x%04X), Seq: %d, Data: %s", respHdr.MsgID, respHdr.MsgID, respHdr.Sequence, string(respData))
		}

		respStr := strings.TrimSpace(string(respData))
		var resp LoginResp
		if strings.HasPrefix(respStr, "{") {
			if err := json.Unmarshal([]byte(respStr), &resp); err != nil {
				return fmt.Errorf("failed to parse login response: %w (raw: %s)", err, respStr)
			}
		} else {
			cipherBytes, decErr := base64.StdEncoding.DecodeString(respStr)
			if decErr == nil {
				plainBytes, decErr2 := decryptAES128CBC([]byte(DefaultSofiaAESKey), cipherBytes)
				if decErr2 == nil {
					_ = json.Unmarshal(plainBytes, &resp)
				}
			}
			if resp.Ret == 0 && resp.SessionID == "" {
				return fmt.Errorf("failed to parse encrypted login response: %s", respStr)
			}
		}

		sessionStr := strings.TrimPrefix(resp.SessionID, "0x")
		var parsedSessionID uint32
		if sessionStr != "" {
			if sID, err := strconv.ParseUint(sessionStr, 16, 32); err == nil {
				parsedSessionID = uint32(sID)
			}
		}

		if resp.Ret == 100 || resp.Ret == 0 {
			c.sessionID = parsedSessionID
			c.effectivePassword = cand.val
			c.isLoggedIn = true
			if len(c.communicateKey) == 16 || (claim != nil && (claim.DataEncryptionType["AES"] || claim.DataEncryptionType["AESV2"])) {
				c.dataEncryptionAES = true
				if claim != nil && len(claim.NotEncryptMsgID) > 0 {
					c.initNotEncryptMsgIDs(claim.NotEncryptMsgID)
				}
				logger.Debug("Xiongmai", "🔐 Activated session payload encryption via AES-128-CBC (CommunicateKey, %d unencrypted MsgIDs whitelisted)",
					len(c.notEncryptMsgIDs))
			}
			logger.Info("Xiongmai", "🔑 Authenticated successfully using RSA/AES (%s, User: %s, SessionID: 0x%08X)",
				cand.label, cleanUser, c.sessionID)
			if err := c.startSerialTransLocked(); err != nil {
				logger.Warn("Xiongmai", "⚠️ Failed to start OPTrans RS232 bridge: %v", err)
			}
			return nil
		}

		logger.Debug("Xiongmai", "ℹ️ RSA Candidate #%d [%s] rejected by camera (Ret: %d: %s)", i+1, cand.label, resp.Ret, formatLoginError(resp.Ret))
		lastErr = fmt.Errorf("camera RSA login rejected: %s", formatLoginError(resp.Ret))
		if resp.Ret != 106 && resp.Ret != 124 && resp.Ret != 129 {
			return lastErr
		}
	}

	return lastErr
}

// loginLocked performs adaptive authentication negotiation:
// 1. Probes camera encryption and authentication capabilities via OPMonitor Claim (MsgID 1413).
// 2. If camera advertises RSA encryption (mandated by V4.03.R12), executes RSA-1024 + AES-128 handshake.
// 3. If Claim is unsupported or camera specifies legacy auth, attempts streamlined legacy candidates.
func (c *Client) loginLocked() error {
	logger.Debug("Xiongmai", "🔍 Login check: user=%q (password configured: %v, length: %d chars)",
		c.user, c.password != "", len(c.password))

	// Step 1: Probe camera encryption and authentication capabilities via OPMonitor Claim
	claim, err := c.queryClaimLocked()
	if err != nil {
		logger.Debug("Xiongmai", "ℹ️ OPMonitor Claim probe not supported or failed (%v), falling back to legacy login", err)
	} else if claim != nil {
		logger.Trace("Xiongmai", "🔐 Camera advertised security: EncryptAlgo=%q Bits=%d RSA=%v MD5=%v NONE=%v",
			claim.EncryptAlgo, claim.Bits, claim.LoginEncryptionType.RSA, claim.LoginEncryptionType.MD5, claim.LoginEncryptionType.NONE)

		if claim.LoginEncryptionType.RSA && claim.PublicKey != "" {
			logger.Debug("Xiongmai", "🔐 Camera mandates RSA encrypted login (Bits: %d, Algo: %s)", claim.Bits, claim.EncryptAlgo)
			if rsaErr := c.loginRSALocked(claim); rsaErr == nil {
				return nil
			} else {
				logger.Warn("Xiongmai", "⚠️ RSA login attempt failed: %v", rsaErr)
			}
		}
	}

	// Step 2: Streamlined legacy authentication fallback
	candidates := c.getPasswordCandidates()
	var lastErr error
	var fallbackSessionID uint32

	for i, cand := range candidates {
		loginReq := LoginReq{
			EncryptType: cand.encryptType,
			LoginType:   cand.loginType,
			PassWord:    cand.password,
			UserName:    cand.user,
		}

		payload, err := json.Marshal(loginReq)
		if err != nil {
			return err
		}

		// Send login packet via sendRawPacketLocked to prevent logging credentials in Trace mode (CodeQL: CWE-312)
		logger.Trace("Xiongmai", "-> Sofia MsgID: %d (0x%04X), Seq: %d [Candidate #%d/%d: %s (User: %s, EncryptType: %s, LoginType: %q, PwdLen: %d)]",
			MsgLoginReq, MsgLoginReq, c.sequence+1, i+1, len(candidates), cand.label, cand.user, cand.encryptType, cand.loginType, len(cand.password))
		respData, respHdr, err := c.sendRawPacketLocked(MsgLoginReq, payload)
		if err != nil {
			return err
		}
		if respHdr != nil {
			logger.Trace("Xiongmai", "<- Sofia MsgID: %d (0x%04X), Seq: %d, Data: %s", respHdr.MsgID, respHdr.MsgID, respHdr.Sequence, string(respData))
		}

		var resp LoginResp
		if err := json.Unmarshal(respData, &resp); err != nil {
			return fmt.Errorf("failed to parse login response: %w (raw: %s)", err, string(respData))
		}

		sessionStr := strings.TrimPrefix(resp.SessionID, "0x")
		if sessionStr != "" {
			if sID, err := strconv.ParseUint(sessionStr, 16, 32); err == nil {
				fallbackSessionID = uint32(sID)
			}
		}

		if resp.Ret == 100 || resp.Ret == 0 {
			c.sessionID = fallbackSessionID
			if cand.password == "" {
				c.effectivePassword = ""
			} else {
				c.effectivePassword = cand.password
			}

			c.isLoggedIn = true
			logger.Info("Xiongmai", "🔑 Authenticated successfully using %s (User: %s, SessionID: 0x%08X)", cand.label, cand.user, c.sessionID)
			if err := c.startSerialTransLocked(); err != nil {
				logger.Warn("Xiongmai", "⚠️ Failed to start OPTrans RS232 bridge: %v", err)
			}
			return nil
		}

		logger.Debug("Xiongmai", "ℹ️ Candidate #%d [%s] rejected by camera (Ret: %d: %s)", i+1, cand.label, resp.Ret, formatLoginError(resp.Ret))
		logger.Trace("Xiongmai", "🔍 Raw response payload: %s", string(respData))
		if resp.EncryptAlgo != "" || resp.PublicKey != "" || resp.Token != "" || resp.Bits != 0 {
			logger.Trace("Xiongmai", "🔐 Camera advertised security parameters: EncryptAlgo=%q Bits=%d Token=%q PublicKey=%s",
				resp.EncryptAlgo, resp.Bits, resp.Token, resp.PublicKey)
		}
		var rawMap map[string]interface{}
		if err := json.Unmarshal(respData, &rawMap); err == nil {
			for k, v := range rawMap {
				if k != "Name" && k != "Ret" && k != "SessionID" {
					logger.Trace("Xiongmai", "🔍 Camera login response parameter: %s = %v", k, v)
				}
			}
		}

		lastErr = fmt.Errorf("camera login rejected: %s", formatLoginError(resp.Ret))
		if resp.Ret != 124 && resp.Ret != 129 {
			return lastErr
		}
	}

	// Resilient fallback mode when camera returns Code 124 (encryption subsystem mismatch)
	if fallbackSessionID != 0 {
		c.sessionID = fallbackSessionID
		c.effectivePassword = strings.TrimSpace(c.password)
		c.isLoggedIn = false
		logger.Warn("Xiongmai", "⚠️ Sofia login returned code 124 (EE_ACCOUNT_PWD_ENCRYPT_ERROR: auth subsystem inactive or password mismatch)")
		logger.Info("Xiongmai", "📡 Proceeding in Resilient Streaming Mode with assigned SessionID 0x%08X (RTSP Port 554 active)", c.sessionID)
		return nil
	}

	logger.Error("Xiongmai", "❌ All %d authentication candidates rejected by camera (check username and device password)", len(candidates))
	return lastErr
}

// IsLoggedIn returns whether a fully authenticated session exists on port 34567.
func (c *Client) IsLoggedIn() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isLoggedIn
}

// GetSessionID returns the active Sofia session ID.
func (c *Client) GetSessionID() uint32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessionID
}

// GetAddr returns the configured Sofia camera target address (host:port).
func (c *Client) GetAddr() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.addr
}

// EnableRTSP is deprecated and kept as a no-op for backwards compatibility.
// Xiongmai video is streamed natively via Sofia NetIP port 34567 (MsgID 1410/1412),
// completely eliminating the need for RTSP port 554 on the camera.
func (c *Client) EnableRTSP() error {
	return nil
}

// EnsureH264Encoding queries the camera's Simplify.Encode configuration (MsgID 1040).
// If the camera is set to H.265 (HEVC), it automatically reconfigures it to H.264 (MsgID 1042)
// to ensure standard RTSP and ONVIF Profile S compatibility.
func (c *Client) EnsureH264Encoding() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	sessionHex := fmt.Sprintf("0x%08X", c.sessionID)
	getReq := map[string]interface{}{
		"Name":      "Simplify.Encode",
		"SessionID": sessionHex,
	}
	getPayload, err := json.Marshal(getReq)
	if err != nil {
		return err
	}

	logger.Debug("Xiongmai", "📡 Querying video encode configuration (Simplify.Encode)...")
	resp, err := c.sendPacketLocked(MsgConfigGetReq, getPayload)
	if err != nil {
		return fmt.Errorf("failed to query Simplify.Encode: %w", err)
	}

	var baseResp struct {
		Name           string          `json:"Name"`
		Ret            int             `json:"Ret"`
		SessionID      string          `json:"SessionID"`
		SimplifyEncode json.RawMessage `json:"Simplify.Encode"`
	}
	if err := json.Unmarshal(resp, &baseResp); err != nil {
		return fmt.Errorf("failed to parse Simplify.Encode response: %w", err)
	}
	if baseResp.Ret != 100 && baseResp.Ret != 0 {
		return fmt.Errorf("camera returned error code %d for Simplify.Encode query", baseResp.Ret)
	}

	// Simplify.Encode can be either an array of objects or a single object
	var items []SimplifyEncodeItem
	var single SimplifyEncodeItem
	isArray := false
	if err := json.Unmarshal(baseResp.SimplifyEncode, &items); err == nil && len(items) > 0 {
		isArray = true
	} else if err := json.Unmarshal(baseResp.SimplifyEncode, &single); err == nil {
		items = []SimplifyEncodeItem{single}
	} else {
		logger.Debug("Xiongmai", "ℹ️ Could not unmarshal Simplify.Encode payload: %s", string(baseResp.SimplifyEncode))
		return nil
	}

	mainVideo := &items[0].MainFormat.Video
	c.videoFPS = mainVideo.FPS
	c.videoResolution = mainVideo.Resolution
	c.videoCompression = mainVideo.Compression
	logger.Info("Xiongmai", "🎥 Video encode config: Compression=%s, Resolution=%s, FPS=%d, BitRate=%d kbps, AudioEnable=%v",
		mainVideo.Compression, mainVideo.Resolution, mainVideo.FPS, mainVideo.BitRate, items[0].MainFormat.AudioEnable)

	if items[0].ExtraFormat.Video.Resolution != "" || items[0].ExtraFormat.Video.FPS > 0 {
		extraVideo := &items[0].ExtraFormat.Video
		c.extraFPS = extraVideo.FPS
		c.extraResolution = extraVideo.Resolution
		c.extraCompression = extraVideo.Compression
		logger.Info("Xiongmai", "🎥 Sub-stream encode config (ExtraFormat): Compression=%s, Resolution=%s, FPS=%d, BitRate=%d kbps",
			extraVideo.Compression, extraVideo.Resolution, extraVideo.FPS, extraVideo.BitRate)
	}

	// If compression is not H.264 (e.g. H.265 / HEVC), update it to H.264 for Main and/or ExtraFormat
	needUpdate := false
	compUpper := strings.ToUpper(strings.TrimSpace(mainVideo.Compression))
	if strings.Contains(compUpper, "H.265") || strings.Contains(compUpper, "H265") || strings.Contains(compUpper, "HEVC") {
		logger.Info("Xiongmai", "🔄 Main video compression is %s — switching to H.264 for RTSP/ONVIF Profile S compatibility...", mainVideo.Compression)
		items[0].MainFormat.Video.Compression = "H.264"
		needUpdate = true
	}

	extraCompUpper := strings.ToUpper(strings.TrimSpace(items[0].ExtraFormat.Video.Compression))
	if extraCompUpper != "" && (strings.Contains(extraCompUpper, "H.265") || strings.Contains(extraCompUpper, "H265") || strings.Contains(extraCompUpper, "HEVC")) {
		logger.Info("Xiongmai", "🔄 Sub-stream compression is %s — switching to H.264 for RTSP/ONVIF Profile S compatibility...", items[0].ExtraFormat.Video.Compression)
		items[0].ExtraFormat.Video.Compression = "H.264"
		needUpdate = true
	}

	if needUpdate {
		var encodeVal interface{} = items
		if !isArray {
			encodeVal = items[0]
		}

		setReq := map[string]interface{}{
			"Name":            "Simplify.Encode",
			"SessionID":       sessionHex,
			"Simplify.Encode": encodeVal,
		}
		setPayload, err := json.Marshal(setReq)
		if err != nil {
			return err
		}

		setResp, err := c.sendPacketLocked(MsgConfigSetReq, setPayload)
		if err != nil {
			return fmt.Errorf("failed to set Simplify.Encode to H.264: %w", err)
		}

		var setResult struct {
			Ret int `json:"Ret"`
		}
		if err := json.Unmarshal(setResp, &setResult); err == nil && (setResult.Ret == 100 || setResult.Ret == 0) {
			c.videoCompression = items[0].MainFormat.Video.Compression
			if c.extraCompression != "" {
				c.extraCompression = items[0].ExtraFormat.Video.Compression
			}
			logger.Info("Xiongmai", "✅ Camera video compression successfully switched to H.264")
		} else {
			logger.Warn("Xiongmai", "⚠️ Setting Simplify.Encode to H.264 returned code %d (response: %s)", setResult.Ret, string(setResp))
		}
	} else {
		logger.Info("Xiongmai", "✅ Camera video compression is confirmed H.264")
	}

	return nil
}

// GetVideoFPS returns the video frame rate reported by the camera, optionally for a specific stream type ("Main" or "Extra1").
func (c *Client) GetVideoFPS(streamType ...string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(streamType) > 0 && (strings.EqualFold(streamType[0], "Extra1") || strings.EqualFold(streamType[0], "sub")) {
		if c.extraFPS > 0 {
			return c.extraFPS
		}
	}
	return c.videoFPS
}

// GetVideoCompression returns the video compression reported by Simplify.Encode (e.g. "H.264"),
// optionally for a specific stream type ("Main" or "Extra1").
func (c *Client) GetVideoCompression(streamType ...string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(streamType) > 0 && (strings.EqualFold(streamType[0], "Extra1") || strings.EqualFold(streamType[0], "sub")) {
		if c.extraCompression != "" {
			return c.extraCompression
		}
	}
	return c.videoCompression
}

// GetVideoResolution returns the video resolution reported by the camera (e.g. "720P"), optionally for a specific stream type.
func (c *Client) GetVideoResolution(streamType ...string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(streamType) > 0 && (strings.EqualFold(streamType[0], "Extra1") || strings.EqualFold(streamType[0], "sub")) {
		if c.extraResolution != "" {
			return c.extraResolution
		}
	}
	return c.videoResolution
}

// StartSerialTrans establishes the OPTrans RS232 transparent serial channel (MsgID 1578).
func (c *Client) StartSerialTrans() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.startSerialTransLocked()
}

func (c *Client) startSerialTransLocked() error {
	if c.serialTransActive {
		return nil
	}
	req := OPTransReq{
		Name: "OPTrans",
		OPTrans: OPTransInfo{
			Action:   "Start",
			CommName: "RS232",
		},
		SessionID: fmt.Sprintf("0x%08x", c.sessionID),
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	logger.Debug("Xiongmai", "📡 Starting OPTrans RS232 transparent serial bridge...")
	respData, respHdr, err := c.sendRawPacketLocked(MsgTransStartReq, payload)
	if err != nil {
		return fmt.Errorf("failed to start OPTrans RS232 bridge: %w", err)
	}
	if respHdr != nil && respHdr.MsgID == MsgTransStartResp {
		c.serialTransActive = true
		logger.Info("Xiongmai", "✅ OPTrans RS232 transparent serial bridge active (Session: 0x%08X)", c.sessionID)
		return nil
	}
	logger.Debug("Xiongmai", "ℹ️ OPTrans response: %s", string(respData))
	c.serialTransActive = true
	return nil
}

func (c *Client) ensureSerialTransLocked() error {
	if c.serialTransActive {
		return nil
	}
	return c.startSerialTransLocked()
}

func (c *Client) mcuWaitTimeout() time.Duration {
	if c.mcuTelemetryTimeout > 0 {
		return c.mcuTelemetryTimeout
	}
	return defaultMCUTelemetryTimeout
}

func (c *Client) resetConnLocked() {
	demux := c.demux
	conn := c.conn
	c.demux = nil
	c.conn = nil
	c.isLoggedIn = false
	c.serialTransActive = false
	c.dataEncryptionAES = false
	c.communicateKey = nil
	c.notEncryptMsgIDs = nil
	c.clearTelemetryBuf()
	if demux != nil {
		_ = demux.shutdown()
	} else if conn != nil {
		_ = conn.Close()
	}
}

// SetLightMode switches the L 620 MCU operating mode via OPTrans RS232
// ("on"/"dauerlicht" -> BMdU, "off"/"auto"/"sensor" -> BMbU, "aus" -> BMaU)
// and retries once if the synchronized MCU telemetry still reports the prior mode.
func (c *Client) SetLightMode(mode string) error {
	cmd, expectedMode, err := BuildSetLampModeCommand(mode)
	if err != nil {
		return err
	}
	logger.Info("Xiongmai", "💡 Setting light mode via MCU OPTrans: mode=%q (cmd: %q)", mode, cmd)

	if err := c.SendMCUCommand(cmd); err != nil {
		return err
	}

	if cfg := c.GetLastMCUConfig(); cfg != nil && cfg.Mode != expectedMode {
		logger.Debug("Xiongmai", "🔄 MCU mode still %d after %q (expected %d), retrying once...", cfg.Mode, cmd, expectedMode)
		if err := c.SendMCUCommand(cmd); err != nil {
			return err
		}
	}

	if cfg := c.GetLastMCUConfig(); cfg != nil && cfg.Mode != expectedMode {
		return fmt.Errorf("xiongmai: MCU remained in mode %d after retry for %q (expected %d)", cfg.Mode, mode, expectedMode)
	}
	return nil
}

// SetLightState switches the main lamp on (continuous light) or off (sensor auto) via OPTrans MCU mode.
func (c *Client) SetLightState(on bool) error {
	if on {
		return c.SetLightMode("on")
	}
	return c.SetLightMode("off")
}

// QueryLightState queries the current light state from the Steinel MCU.
func (c *Client) QueryLightState() (bool, error) {
	cfg, err := c.QueryMCUConfig()
	if err != nil {
		if last := c.GetLastMCUConfig(); last != nil {
			return last.IsLightOn(), nil
		}
		return false, err
	}
	return cfg.IsLightOn(), nil
}

// QueryMCUConfig queries the Steinel MCU configuration frame ("BFbU" via OPTrans).
func (c *Client) QueryMCUConfig() (*MCUConfig, error) {
	logger.Trace("Xiongmai MCU", "-> Querying MCU configuration (BFbU via OPTrans)...")
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.ensureSerialTransLocked(); err != nil {
		return nil, err
	}

	beforeSeq, notifyCh := c.telemetrySnapshot()
	_, _, err := c.sendRawPacketLocked(MsgTransSendData, []byte(BuildQueryMCUCommand()))
	if err != nil {
		return nil, fmt.Errorf("failed to send MCU query command: %w", err)
	}

	c.waitForTelemetrySinceLocked(beforeSeq, notifyCh, c.mcuWaitTimeout())

	if cfg := c.GetLastMCUConfig(); cfg != nil {
		return cfg, nil
	}
	return nil, errors.New("no MCU telemetry received after query")
}

// SendMCUCommand sends a raw MCU serial port command via OPTrans RS232 (e.g. "BMdU", "BXaU").
// When a command does not trigger an immediate MsgID 1582 telemetry response, a follow-up
// BFbU status query is issued to keep the serial state and cached MCUConfig synchronized.
func (c *Client) SendMCUCommand(cmd string) error {
	logger.Trace("Xiongmai MCU", "-> MCU Command: %q", cmd)
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.ensureSerialTransLocked(); err != nil {
		return err
	}

	beforeSeq, notifyCh := c.telemetrySnapshot()
	_, _, err := c.sendRawPacketLocked(MsgTransSendData, []byte(cmd))
	if err != nil {
		return fmt.Errorf("failed to send MCU command %q: %w", cmd, err)
	}

	waitTimeout := c.mcuWaitTimeout()
	gotTelemetry := c.waitForTelemetrySinceLocked(beforeSeq, notifyCh, waitTimeout)

	if !gotTelemetry && cmd != BuildQueryMCUCommand() && c.conn != nil {
		logger.Trace("Xiongmai MCU", "-> No immediate 1582 telemetry after %q; syncing MCU state via BFbU...", cmd)
		qSeq, qNotify := c.telemetrySnapshot()
		if _, _, qErr := c.sendRawPacketLocked(MsgTransSendData, []byte(BuildQueryMCUCommand())); qErr != nil {
			return fmt.Errorf("follow-up MCU status sync after %q failed: %w", cmd, qErr)
		}
		c.waitForTelemetrySinceLocked(qSeq, qNotify, waitTimeout)
	}
	return nil
}

// SetLux sets the twilight threshold in lux.
func (c *Client) SetLux(lux int) error {
	return c.SendMCUCommand(BuildSetLuxCommand(lux))
}

// SetDistance sets the PIR motion detection distance (1-10 meters).
func (c *Client) SetDistance(dist int) error {
	return c.SendMCUCommand(BuildSetDistanceCommand(dist))
}

// SetHighlight sets the main light brightness percentage (10-100%).
func (c *Client) SetHighlight(percent int) error {
	return c.SendMCUCommand(BuildSetHighlightCommand(percent))
}

// SetLowlight sets the nightlight brightness percentage (0-50%).
func (c *Client) SetLowlight(percent int) error {
	return c.SendMCUCommand(BuildSetLowlightCommand(percent))
}

// SetHighlightDelay sets the main light delay in seconds.
func (c *Client) SetHighlightDelay(seconds int) error {
	return c.SendMCUCommand(BuildSetHighlightDelayCommand(seconds))
}

// SetLowlightDuration sets the nightlight duration.
func (c *Client) SetLowlightDuration(dur int) error {
	return c.SendMCUCommand(BuildSetLowlightDurationCommand(dur))
}

// SendKeepAlive sends a heartbeat packet to prevent connection timeout.
func (c *Client) SendKeepAlive() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	logger.Trace("Xiongmai", "-> Sending KeepAlive ping (SessionID: 0x%08X)", c.sessionID)
	req := map[string]interface{}{
		"Name":      "KeepAlive",
		"SessionID": fmt.Sprintf("0x%08X", c.sessionID),
	}
	payload, _ := json.Marshal(req)
	_, err := c.sendPacketLocked(MsgKeepAliveReq, payload)
	if err == nil {
		logger.Trace("Xiongmai", "<- KeepAlive acknowledged")
	}
	return err
}

// sendRawPacketWithHeaderLocked encodes the Sofia header with custom channel, totalPkt and sessionID,
// sends the packet over the serialized control writer and awaits the Sequence-correlated response
// from controlDemux without logging request payloads (preventing PassWord leaks - CWE-312).
func (c *Client) sendRawPacketWithHeaderLocked(msgID uint16, channel byte, totalPkt byte, sessionID uint32, payload []byte) ([]byte, *Header, error) {
	return c.sendRawPacketWithTimeoutLocked(msgID, channel, totalPkt, sessionID, payload, 0)
}

func (c *Client) sendRawPacketWithTimeoutLocked(msgID uint16, channel byte, totalPkt byte, sessionID uint32, payload []byte, timeoutOverride time.Duration) ([]byte, *Header, error) {
	demux, err := c.ensureDemuxLocked()
	if err != nil {
		return nil, nil, err
	}

	c.sequence++
	reqSeq := c.sequence

	// Sofia/NetIP payloads require a single 0x00 null terminator; full-slice expression
	// prevents mutating a caller's shared backing array when cap(payload) > len(payload).
	var dataWithTerminator []byte
	if len(payload) > 0 && payload[len(payload)-1] == 0x00 {
		dataWithTerminator = payload
	} else {
		dataWithTerminator = append(payload[:len(payload):len(payload)], 0x00)
	}

	hdr := Header{
		Magic:      HeaderMagic,
		Channel:    channel,
		SessionID:  sessionID,
		Sequence:   reqSeq,
		TotalPkt:   totalPkt,
		MsgID:      msgID,
		DataLength: uint32(len(dataWithTerminator)),
	}

	logger.Trace("Xiongmai", "-> Sofia Raw Packet: MsgID=%d (0x%04X), Seq=%d, Channel=0x%02X, TotalPkt=0x%02X, SessionID=0x%08X, Len=%d",
		hdr.MsgID, hdr.MsgID, hdr.Sequence, hdr.Channel, hdr.TotalPkt, hdr.SessionID, hdr.DataLength)

	waiter, err := demux.registerPending(reqSeq, msgID)
	if err != nil {
		c.resetConnLocked()
		return nil, nil, err
	}
	defer demux.unregisterPending(reqSeq, waiter)

	timeout := timeoutOverride
	if timeout <= 0 {
		timeout = 10 * time.Second
		switch msgID {
		case MsgFileSearchReq, MsgFileSearchResp:
			timeout = 25 * time.Second
		case MsgLogoutReq:
			timeout = 1 * time.Second
		}
	}

	packet := append(hdr.Encode(), dataWithTerminator...)
	if err := demux.writePacket(packet, timeout); err != nil {
		c.resetConnLocked()
		return nil, nil, fmt.Errorf("write error: %w", err)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	closeCh := c.getCloseChan()

	select {
	case resp := <-waiter.ch:
		if resp.hdr != nil && resp.hdr.Sequence > c.sequence && resp.hdr.Sequence-c.sequence <= 1000 {
			c.sequence = resp.hdr.Sequence
		}
		return resp.payload, resp.hdr, nil
	case <-closeCh:
		c.resetConnLocked()
		return nil, nil, errControlClosed
	case <-demux.closedCh:
		readErr := demux.getReadErr()
		c.resetConnLocked()
		return nil, nil, readErr
	case <-demux.done:
		readErr := demux.getReadErr()
		c.resetConnLocked()
		return nil, nil, readErr
	case <-timer.C:
		c.resetConnLocked()
		return nil, nil, fmt.Errorf("timed out waiting for sofia response (msg_id=%d, seq=%d)", msgID, reqSeq)
	}
}

// sendRawPacketLocked encodes the Sofia header, handles transparent AES-128-CBC encryption
// when mandated by the camera, sends the packet and reads/decrypts the response without
// logging sensitive request payloads (CWE-312).
func (c *Client) sendRawPacketLocked(msgID uint16, payload []byte) ([]byte, *Header, error) {
	return c.sendRawPacketWithPayloadTimeoutLocked(msgID, payload, 0)
}

func (c *Client) sendRawPacketWithPayloadTimeoutLocked(msgID uint16, payload []byte, timeoutOverride time.Duration) ([]byte, *Header, error) {
	channel := byte(0)
	actualPayload := payload

	if c.shouldEncrypt(msgID) {
		channel = 0x01
		clean := bytes.TrimRight(payload, "\x00\r\n ")
		if len(clean) > 0 {
			ciphertext, err := encryptAES128CBC(c.communicateKey, clean)
			if err != nil {
				return nil, nil, fmt.Errorf("failed to AES encrypt MsgID %d payload: %w", msgID, err)
			}
			actualPayload = []byte(base64.StdEncoding.EncodeToString(ciphertext))
			logger.Trace("Xiongmai", "🔒 Encrypted MsgID %d (0x%04X) payload via AES-128-CBC (%d -> %d b64 bytes)",
				msgID, msgID, len(clean), len(actualPayload))
		}
	} else if c.dataEncryptionAES {
		channel = 0x01
	}

	cleanPayload, respHdr, err := c.sendRawPacketWithTimeoutLocked(msgID, channel, 0, c.sessionID, actualPayload, timeoutOverride)
	if err != nil {
		return nil, respHdr, err
	}

	// Decrypt response if encrypted (Base64 + AES-128-CBC with CommunicateKey)
	if c.dataEncryptionAES && len(c.communicateKey) == 16 && len(cleanPayload) > 0 && cleanPayload[0] != '{' {
		cipherBytes, decErr := base64.StdEncoding.DecodeString(string(cleanPayload))
		if decErr == nil && len(cipherBytes)%16 == 0 && len(cipherBytes) > 0 {
			plainBytes, decErr2 := decryptAES128CBC(c.communicateKey, cipherBytes)
			if decErr2 == nil {
				logger.Trace("Xiongmai", "🔓 Decrypted MsgID %d (0x%04X) response: %s", respHdr.MsgID, respHdr.MsgID, string(plainBytes))
				cleanPayload = plainBytes
			} else {
				logger.Trace("Xiongmai", "⚠️ Failed to AES decrypt MsgID %d response: %v", respHdr.MsgID, decErr2)
			}
		}
	}

	return cleanPayload, respHdr, nil
}

// sendPacketLocked logs non-sensitive Sofia request/response payloads and delegates to sendRawPacketLocked.
func (c *Client) sendPacketLocked(msgID uint16, payload []byte) ([]byte, error) {
	logger.Trace("Xiongmai", "-> Sofia MsgID: %d (0x%04X), Seq: %d, Data: %s", msgID, msgID, c.sequence+1, string(payload))
	cleanPayload, respHdr, err := c.sendRawPacketLocked(msgID, payload)
	if err == nil && respHdr != nil {
		logger.Trace("Xiongmai", "<- Sofia MsgID: %d (0x%04X), Seq: %d, Data: %s", respHdr.MsgID, respHdr.MsgID, respHdr.Sequence, string(cleanPayload))
	}
	return cleanPayload, err
}

// SendPacket sends a Sofia message and awaits the response.
func (c *Client) SendPacket(msgID uint16, data []byte) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sendPacketLocked(msgID, data)
}

// SendPacketWithTimeout sends a Sofia message with an explicit response timeout.
func (c *Client) SendPacketWithTimeout(msgID uint16, data []byte, timeout time.Duration) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	logger.Trace("Xiongmai", "-> Sofia MsgID: %d (0x%04X), Seq: %d, Data: %s", msgID, msgID, c.sequence+1, string(data))
	cleanPayload, respHdr, err := c.sendRawPacketWithPayloadTimeoutLocked(msgID, data, timeout)
	if err == nil && respHdr != nil {
		logger.Trace("Xiongmai", "<- Sofia MsgID: %d (0x%04X), Seq: %d, Data: %s", respHdr.MsgID, respHdr.MsgID, respHdr.Sequence, string(cleanPayload))
	}
	return cleanPayload, err
}

// EncryptSessionPayload encrypts plaintext JSON using AES-128-CBC with the session's
// CommunicateKey, 16 zero-bytes IV, PKCS#7 padding, standard Base64 encoding, and a trailing NUL byte.
func (c *Client) EncryptSessionPayload(plaintext []byte) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.communicateKey) != 16 {
		return nil, errors.New("communicate key is not 16 bytes")
	}
	clean := bytes.TrimRight(plaintext, "\x00\r\n ")
	ciphertext, err := encryptAES128CBC(c.communicateKey, clean)
	if err != nil {
		return nil, fmt.Errorf("AES encryption failed: %w", err)
	}
	b64 := base64.StdEncoding.EncodeToString(ciphertext)
	return append([]byte(b64), 0x00), nil
}

// DecryptSessionPayload decrypts a Base64-encoded, AES-128-CBC encrypted payload with CommunicateKey.
func (c *Client) DecryptSessionPayload(cipherText []byte) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.communicateKey) != 16 {
		return nil, errors.New("communicate key is not 16 bytes")
	}
	clean := bytes.TrimRight(cipherText, "\x00\r\n ")
	cipherBytes, err := base64.StdEncoding.DecodeString(string(clean))
	if err != nil {
		return nil, fmt.Errorf("base64 decode failed: %w", err)
	}
	return decryptAES128CBC(c.communicateKey, cipherBytes)
}

// IsDataEncryptionAES returns true if AES session payload encryption is active.
func (c *Client) IsDataEncryptionAES() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dataEncryptionAES && len(c.communicateKey) == 16
}

// SetTime sets the system clock on the camera using OPTimeSetting (MsgID 1450).
func (c *Client) SetTime(t time.Time) error {
	c.mu.Lock()
	conn := c.conn
	isLogged := c.isLoggedIn
	sessID := c.sessionID
	c.mu.Unlock()

	if conn == nil || !isLogged {
		return errors.New("client not connected or logged in")
	}

	timeStr := t.Local().Format("2006-01-02 15:04:05")
	payload := map[string]interface{}{
		"Name":          "OPTimeSetting",
		"OPTimeSetting": timeStr,
		"SessionID":     fmt.Sprintf("0x%08x", sessID),
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	respBytes, err := c.SendPacket(MsgTimeSettingReq, payloadBytes)
	if err != nil {
		return fmt.Errorf("OPTimeSetting failed: %w", err)
	}

	logger.Info("Xiongmai", "⏰ Camera system clock updated to %s", timeStr)
	logger.Trace("Xiongmai", "OPTimeSetting response: %s", string(respBytes))
	return nil
}

func (c *Client) getCloseChan() chan struct{} {
	c.closeMu.Lock()
	ch := c.closeChan
	c.closeMu.Unlock()
	return ch
}

func (c *Client) signalCloseChan() {
	c.closeMu.Lock()
	if c.closeChan != nil {
		select {
		case <-c.closeChan:
		default:
			close(c.closeChan)
		}
	}
	c.closeMu.Unlock()
}

// Close gracefully logs out and closes the connection.
func (c *Client) Close() error {
	c.closed.Store(true)
	// Wake any in-flight SendPacket waiting on a response BEFORE acquiring c.mu so Close() never stalls 10-25s.
	c.signalCloseChan()

	c.mu.Lock()

	var demux *controlDemux
	var closeErr error
	if c.conn != nil {
		if c.isLoggedIn {
			// Bound logout write so Close() never stalls on an unresponsive camera.
			req := map[string]any{
				"Name":      "OPUserLogout",
				"SessionID": fmt.Sprintf("0x%08X", c.sessionID),
			}
			payload, _ := json.Marshal(req)
			channel := byte(0)
			if c.shouldEncrypt(MsgLogoutReq) {
				channel = 0x01
				if encrypted, err := encryptAES128CBC(c.communicateKey, payload); err == nil {
					payload = []byte(base64.StdEncoding.EncodeToString(encrypted))
				}
			} else if c.dataEncryptionAES {
				channel = 0x01
			}
			c.sequence++
			hdr := Header{
				Magic:      HeaderMagic,
				Channel:    channel,
				SessionID:  c.sessionID,
				Sequence:   c.sequence,
				MsgID:      MsgLogoutReq,
				DataLength: uint32(len(payload) + 1),
			}
			logoutPkt := append(hdr.Encode(), append(payload, 0x00)...)
			if c.demux != nil {
				_ = c.demux.writePacket(logoutPkt, 1*time.Second)
			} else {
				_ = c.conn.SetWriteDeadline(time.Now().Add(1 * time.Second))
				_, _ = c.conn.Write(logoutPkt)
			}
		}
		demux = c.demux
		conn := c.conn
		c.demux = nil
		c.conn = nil
		c.isLoggedIn = false
		c.serialTransActive = false
		c.dataEncryptionAES = false
		c.communicateKey = nil
		c.notEncryptMsgIDs = nil
		c.clearTelemetryBuf()
		if demux != nil {
			closeErr = demux.shutdown()
		} else if conn != nil {
			closeErr = conn.Close()
		}
	}
	c.mu.Unlock()

	if demux != nil {
		demux.waitClosed(controlCloseWaitTimeout)
	}
	return closeErr
}

// DiscoveredDevice holds network and identification details of a detected camera.
type DiscoveredDevice struct {
	SerialNo string `json:"sn"`
	IP       string `json:"ip"`
	Port     int    `json:"port"`
	HostName string `json:"host_name"`
	MAC      string `json:"mac"`
}

// DiscoverDevices sends a UDP broadcast probe (1530) to port 34569 and collects discovery responses (1531).
func DiscoverDevices(timeout time.Duration) ([]DiscoveredDevice, error) {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}

	laddr, err := net.ResolveUDPAddr("udp4", ":0")
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", laddr)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	bcastAddr, err := net.ResolveUDPAddr("udp4", "255.255.255.255:34569")
	if err != nil {
		return nil, err
	}

	logger.Trace("Xiongmai Discovery", "📡 Sending UDP search broadcast to %s...", bcastAddr)

	// 20-byte Sofia Header for MsgSearchDeviceReq (1530)
	hdr := Header{
		Magic:      HeaderMagic,
		Channel:    0x00,
		TotalPkt:   0,
		CurPkt:     0,
		MsgID:      MsgSearchDeviceReq,
		DataLength: 0,
	}
	probePkt := hdr.Encode()

	if _, err := conn.WriteToUDP(probePkt, bcastAddr); err != nil {
		return nil, err
	}

	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	var devices []DiscoveredDevice
	seen := make(map[string]bool)
	buf := make([]byte, 2048)

	for {
		n, remoteAddr, err := conn.ReadFrom(buf)
		if err != nil {
			break // Timeout or read error
		}
		if n < HeaderLength {
			continue
		}
		hdr, err := DecodeHeader(buf[:HeaderLength])
		if err != nil || hdr.MsgID != MsgSearchDeviceResp {
			continue
		}

		payload := strings.TrimRight(string(buf[HeaderLength:n]), "\x00\r\n ")
		logger.Trace("Xiongmai Discovery", "<- Discovered device response from %s (%d bytes): %s", remoteAddr, n, payload)
		var respMap map[string]interface{}
		if err := json.Unmarshal([]byte(payload), &respMap); err != nil {
			continue
		}

		var sn, ip, hostName, mac string
		port := DefaultPort

		if netCommon, ok := respMap["NetWork.NetCommon"].(map[string]interface{}); ok {
			if s, ok := netCommon["SN"].(string); ok && s != "" {
				sn = s
			} else if s, ok := netCommon["SerialNo"].(string); ok && s != "" {
				sn = s
			}
			if s, ok := netCommon["HostIP"].(string); ok {
				ip = s
			}
			if s, ok := netCommon["HostName"].(string); ok {
				hostName = s
			}
			if s, ok := netCommon["MAC"].(string); ok {
				mac = s
			}
			if p, ok := netCommon["TCPPort"].(float64); ok && p > 0 {
				port = int(p)
			}
		}

		if ip != "" && !seen[ip] {
			seen[ip] = true
			devices = append(devices, DiscoveredDevice{
				SerialNo: sn,
				IP:       ip,
				Port:     port,
				HostName: hostName,
				MAC:      mac,
			})
		}
	}

	return devices, nil
}
