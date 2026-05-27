package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// releasePlatform is one entry in the releases API platforms map.
type releasePlatform struct {
	URL    string `json:"url"`
	Sha256 string `json:"sha256"` // hex hash OR URL to a .sha256 file
}

// releasesAPIResponse is the shape of GET /api/releases/latest.
type releasesAPIResponse struct {
	Version   string                     `json:"version"`
	Platforms map[string]releasePlatform `json:"platforms"`
}

// currentPlatformKey returns the canonical platform key matching the running binary
// (e.g. "linux-amd64", "darwin-arm64", "windows-amd64").
func currentPlatformKey() string {
	os   := runtime.GOOS
	arch := runtime.GOARCH
	// Normalise arm variant names to match release asset names.
	if arch == "x86_64" {
		arch = "amd64"
	}
	return os + "-" + arch
}

// isNewerVersion reports whether candidate is strictly newer than current
// using simple major.minor.patch semver comparison.
func isNewerVersion(candidate, current string) bool {
	parse := func(v string) (major, minor, patch int) {
		v = strings.TrimPrefix(v, "v")
		fmt.Sscanf(v, "%d.%d.%d", &major, &minor, &patch)
		return
	}
	cm, cn, cp := parse(candidate)
	rm, rn, rp := parse(current)
	if cm != rm {
		return cm > rm
	}
	if cn != rn {
		return cn > rn
	}
	return cp > rp
}

// checkAndUpdate fetches the releases API and, if a newer binary is available
// for this platform, downloads it, verifies its SHA256, atomically replaces the
// running executable, and re-execs the process.
//
// All failures are logged and silently ignored — the node continues running on
// the current version if anything goes wrong.
func checkAndUpdate(cfg *Config, latestVersion, releasesAPI string) {
	if !isNewerVersion(latestVersion, cfg.Version) {
		return
	}
	log.Printf("[update] newer version available: %s (current: %s) — starting self-update", latestVersion, cfg.Version)

	client := &http.Client{Timeout: 60 * time.Second}

	// 1. Fetch releases API to get platform download URL + SHA256.
	resp, err := client.Get(releasesAPI)
	if err != nil {
		log.Printf("[update] failed to fetch releases API: %v", err)
		return
	}
	defer resp.Body.Close()

	var rel releasesAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		log.Printf("[update] failed to decode releases API response: %v", err)
		return
	}

	platformKey := currentPlatformKey()
	plat, ok := rel.Platforms[platformKey]
	if !ok {
		log.Printf("[update] no release asset found for platform %q — skipping update", platformKey)
		return
	}

	// 2. Download new binary to a temp file next to the current executable.
	exe, err := os.Executable()
	if err != nil {
		log.Printf("[update] cannot determine executable path: %v", err)
		return
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		log.Printf("[update] cannot resolve symlinks for %s: %v", exe, err)
		return
	}

	log.Printf("[update] downloading %s …", plat.URL)
	binResp, err := client.Get(plat.URL)
	if err != nil {
		log.Printf("[update] binary download failed: %v", err)
		return
	}
	defer binResp.Body.Close()

	tmpPath := exe + ".update_tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		log.Printf("[update] cannot create temp file: %v", err)
		return
	}

	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(f, h), binResp.Body)
	f.Close()
	if err != nil {
		log.Printf("[update] write error after %d bytes: %v", written, err)
		os.Remove(tmpPath)
		return
	}

	// 3. Verify SHA256.
	expectedHash := plat.Sha256
	if strings.HasPrefix(expectedHash, "https://") || strings.HasPrefix(expectedHash, "http://") {
		// sha256 field is a URL pointing to a .sha256 file — fetch it.
		shaResp, err := client.Get(expectedHash)
		if err != nil {
			log.Printf("[update] failed to fetch SHA256 file: %v", err)
			os.Remove(tmpPath)
			return
		}
		raw, _ := io.ReadAll(io.LimitReader(shaResp.Body, 256))
		shaResp.Body.Close()
		// Format: "<hex>  <filename>" or just "<hex>"
		if parts := strings.Fields(string(raw)); len(parts) > 0 {
			expectedHash = strings.ToLower(parts[0])
		}
	}

	actualHash := hex.EncodeToString(h.Sum(nil))
	if expectedHash != "" && !strings.EqualFold(actualHash, expectedHash) {
		log.Printf("[update] SHA256 mismatch! expected=%s actual=%s — aborting", expectedHash, actualHash)
		os.Remove(tmpPath)
		return
	}
	log.Printf("[update] SHA256 verified (%s…)", actualHash[:16])

	// 4. Atomically replace the current binary.
	if err := os.Rename(tmpPath, exe); err != nil {
		log.Printf("[update] failed to replace binary: %v", err)
		os.Remove(tmpPath)
		return
	}
	log.Printf("[update] binary replaced — restarting as v%s", latestVersion)

	// 5. Re-exec (platform-specific).
	doRestart(exe)
}
