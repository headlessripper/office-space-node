package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// licensePublicKeyHex is the hex-encoded Ed25519 public key used to verify air-gapped
// license files. Replace this with the real key before distributing the binary.
// Generate with: openssl genpkey -algorithm ed25519 | openssl pkey -pubout
// then extract raw bytes and hex-encode.
//
// Alternatively set OFFICE_SPACE_LICENSE_PUBLIC_KEY_HEX at runtime (dev/testing only).
const licensePublicKeyHex = "38dd72ed42d1ce3a30a7de95bea909f07c2f58a6b0ed9652351533b7d484fbd8"

// LicenseMode indicates how the node validated its license.
type LicenseMode string

const (
	LicenseModeOnline    LicenseMode = "online"
	LicenseModeAirgapped LicenseMode = "airgapped"
)

// LicenseInfo holds the capabilities the node is authorised to provide.
type LicenseInfo struct {
	OrgId      string
	OrgName    string
	Plan       string
	MaxDevices int
	Relay      bool
	Mode       LicenseMode
	ExpiresAt  time.Time // zero value = no expiry (online mode renews continuously)
}

// registerResponse is the JSON payload returned by POST /api/nodes/register.
type registerResponse struct {
	Ok      bool   `json:"ok"`
	OrgId   string `json:"orgId"`
	OrgName string `json:"orgName"`
	Plan    string `json:"plan"`
	Error   string `json:"error,omitempty"`
}

// airgappedPayload is the JSON embedded in a .zlic file.
type airgappedPayload struct {
	OrgId       string `json:"orgId"`
	OrgName     string `json:"orgName"`
	Plan        string `json:"plan"`
	MaxDevices  int    `json:"maxDevices"`
	Relay       bool   `json:"relay"`
	HistoryDays int    `json:"historyDays"`
	IssuedAt    string `json:"issuedAt"`
	ExpiresAt   string `json:"expiresAt"`
}

// resolveLicense authenticates this node with the Zashiron API (online mode) or
// verifies a local .zlic file (air-gapped mode) and returns the node's capabilities.
func resolveLicense(cfg *Config, nodeId string) (*LicenseInfo, error) {
	if cfg.LicenseFile != "" {
		return resolveAirgapped(cfg.LicenseFile)
	}
	return resolveOnline(cfg, nodeId)
}

// resolveOnline calls POST /api/nodes/register and validates the org key / plan.
func resolveOnline(cfg *Config, nodeId string) (*LicenseInfo, error) {
	if cfg.OrgKey == "" {
		return nil, fmt.Errorf("--org-key (or OFFICE_SPACE_ORG_KEY) is required for online mode")
	}

	mode := "primary"
	if strings.ToLower(cfg.Mode) == "branch" {
		mode = "branch"
	}

	body, _ := json.Marshal(map[string]interface{}{
		"nodeId":      nodeId,
		"mode":        mode,
		"host":        cfg.Host,
		"port":        cfg.Port,
		"version":     cfg.Version,
		"licenseMode": "online",
	})

	// Registration is retried with back-off so a transient network blip or a
	// serverless cold start doesn't kill startup. Auth/plan failures (401/403)
	// are returned immediately - retrying those is pointless.
	client := &http.Client{Timeout: 20 * time.Second}
	backoffs := []time.Duration{0, 3 * time.Second, 6 * time.Second, 12 * time.Second}

	var raw []byte
	var statusCode int
	var lastErr error

	for attempt, wait := range backoffs {
		if wait > 0 {
			log.Printf("[license] register attempt %d failed, retrying in %s…", attempt, wait)
			time.Sleep(wait)
		}

		req, err := http.NewRequest(http.MethodPost, cfg.APIURL+"/api/nodes/register", bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("building register request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Org-Key", cfg.OrgKey)

		resp, err := client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("calling /api/nodes/register: %w", err)
			continue // network error - retry
		}
		raw, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		statusCode = resp.StatusCode

		// Don't retry auth / plan rejections - they won't change.
		if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
			break
		}
		// Success or a non-retryable client error - stop.
		if statusCode == http.StatusOK || (statusCode >= 400 && statusCode < 500) {
			lastErr = nil
			break
		}
		// 5xx - server hiccup, retry.
		lastErr = fmt.Errorf("registration failed (HTTP %d): %s", statusCode, raw)
	}

	if lastErr != nil {
		return nil, lastErr
	}

	if statusCode == http.StatusForbidden {
		var errResp struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &errResp)
		return nil, fmt.Errorf("registration denied (plan too low): %s", errResp.Error)
	}
	if statusCode != http.StatusOK {
		return nil, fmt.Errorf("registration failed (HTTP %d): %s", statusCode, raw)
	}

	var reg registerResponse
	if err := json.Unmarshal(raw, &reg); err != nil {
		return nil, fmt.Errorf("decoding register response: %w", err)
	}
	if !reg.Ok {
		return nil, fmt.Errorf("registration not ok: %s", reg.Error)
	}

	maxDevices := 100
	if reg.Plan == "enterprise" {
		maxDevices = 10000
	}

	return &LicenseInfo{
		OrgId:      reg.OrgId,
		OrgName:    reg.OrgName,
		Plan:       reg.Plan,
		MaxDevices: maxDevices,
		Relay:      true,
		Mode:       LicenseModeOnline,
	}, nil
}

// resolveAirgapped reads a .zlic file, verifies the Ed25519 signature, and returns
// the encoded capabilities. Returns an error if the file is tampered or expired.
func resolveAirgapped(path string) (*LicenseInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading license file %s: %w", path, err)
	}

	parts := strings.SplitN(strings.TrimSpace(string(data)), ".", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid license file format (expected <payload>.<signature>)")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("decoding license payload: %w", err)
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("decoding license signature: %w", err)
	}

	pubKey, err := resolvePublicKey()
	if err != nil {
		return nil, fmt.Errorf("loading license public key: %w", err)
	}

	if !ed25519.Verify(pubKey, payloadBytes, sigBytes) {
		return nil, fmt.Errorf("license signature verification failed - file may be tampered")
	}

	var payload airgappedPayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return nil, fmt.Errorf("parsing license payload: %w", err)
	}

	expiresAt, err := time.Parse(time.RFC3339, payload.ExpiresAt)
	if err != nil {
		return nil, fmt.Errorf("parsing expiresAt: %w", err)
	}
	if time.Now().After(expiresAt) {
		return nil, fmt.Errorf("license expired at %s", expiresAt.Format(time.RFC3339))
	}

	log.Printf("[license] air-gapped license verified for org=%s plan=%s expires=%s",
		payload.OrgName, payload.Plan, payload.ExpiresAt)

	return &LicenseInfo{
		OrgId:      payload.OrgId,
		OrgName:    payload.OrgName,
		Plan:       payload.Plan,
		MaxDevices: payload.MaxDevices,
		Relay:      payload.Relay,
		Mode:       LicenseModeAirgapped,
		ExpiresAt:  expiresAt,
	}, nil
}

// resolvePublicKey returns the Ed25519 public key for license verification.
// Prefers OFFICE_SPACE_LICENSE_PUBLIC_KEY_HEX env var over the compiled-in constant.
func resolvePublicKey() (ed25519.PublicKey, error) {
	hexStr := os.Getenv("OFFICE_SPACE_LICENSE_PUBLIC_KEY_HEX")
	if hexStr == "" {
		hexStr = licensePublicKeyHex
	}
	if strings.HasPrefix(hexStr, "REPLACE_") {
		return nil, fmt.Errorf("license public key not set - compile with the real key or set OFFICE_SPACE_LICENSE_PUBLIC_KEY_HEX")
	}
	raw, err := hexDecode(hexStr)
	if err != nil {
		return nil, fmt.Errorf("decoding public key hex: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("public key must be %d bytes, got %d", ed25519.PublicKeySize, len(raw))
	}
	return ed25519.PublicKey(raw), nil
}

func hexDecode(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if len(s)%2 != 0 {
		return nil, fmt.Errorf("odd-length hex string")
	}
	b := make([]byte, len(s)/2)
	for i := 0; i < len(s); i += 2 {
		var v byte
		hi := hexNibble(s[i])
		lo := hexNibble(s[i+1])
		if hi < 0 || lo < 0 {
			return nil, fmt.Errorf("invalid hex character at position %d", i)
		}
		v = byte(hi<<4) | byte(lo)
		b[i/2] = v
	}
	return b, nil
}

func hexNibble(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// loadOrCreateNodeID reads the node UUID from a file, or generates and saves a new one.
func loadOrCreateNodeID(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		id := strings.TrimSpace(string(data))
		if id != "" {
			return id, nil
		}
	}
	id := newUUID()
	if err := os.WriteFile(path, []byte(id), 0600); err != nil {
		return "", fmt.Errorf("saving node-id to %s: %w", path, err)
	}
	log.Printf("[node] generated new nodeId=%s", id)
	return id, nil
}

// newUUID returns a random UUID v4 string using crypto/rand.
func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("crypto/rand unavailable: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant bits
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
