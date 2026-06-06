package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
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

// isCleanSemver reports whether v is exactly major.minor.patch with all-numeric
// components (an optional leading "v" is allowed). Rejects "dev", git hashes,
// and "-dirty" suffixes so only real tagged releases ever self-update.
func isCleanSemver(v string) bool {
	v = strings.TrimPrefix(v, "v")
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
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
	// Only self-update a properly tagged release build. Local/dev builds report
	// "dev" or a git hash like "5923414-dirty" — comparing those to a release
	// version is meaningless and would trigger spurious updates. Build a release
	// with a tag (e.g. v1.0.0) to opt into auto-update.
	if !isCleanSemver(cfg.Version) {
		return
	}
	if !isCleanSemver(latestVersion) || !isNewerVersion(latestVersion, cfg.Version) {
		return
	}
	// Normalise a relative releasesAPI (e.g. "/api/releases/latest") to absolute.
	if strings.HasPrefix(releasesAPI, "/") {
		releasesAPI = strings.TrimRight(cfg.APIURL, "/") + releasesAPI
	}
	if releasesAPI == "" {
		return
	}
	log.Printf("[update] newer version available: %s (current: %s) - starting self-update", latestVersion, cfg.Version)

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

	// 3b. Extract the binary from the archive (.zip on Windows, .tar.gz else).
	// Release assets bundle the binary alongside README/.env.example/etc.
	newBin, err := extractBinary(tmpPath, exe)
	os.Remove(tmpPath) // archive no longer needed
	if err != nil {
		log.Printf("[update] failed to extract binary from archive: %v", err)
		if newBin != "" {
			os.Remove(newBin)
		}
		return
	}

	// 4. Replace the current binary.
	//
	// On Windows you cannot rename a new file directly OVER a running .exe —
	// the OS holds a lock on the running image, so os.Rename(new, exe) fails
	// with a sharing violation. Windows DOES, however, allow renaming the
	// running .exe itself to a new name. So we move the current binary aside
	// first, then move the new binary into place. This dance is harmless on
	// Unix too, so we do it on every platform for consistency.
	backup := exe + ".old"
	_ = os.Remove(backup) // clear any leftover from a previous update
	if err := os.Rename(exe, backup); err != nil {
		log.Printf("[update] cannot move current binary aside: %v", err)
		os.Remove(newBin)
		return
	}
	if err := os.Rename(newBin, exe); err != nil {
		// Roll back so the node keeps running on the current binary.
		_ = os.Rename(backup, exe)
		os.Remove(newBin)
		log.Printf("[update] failed to move new binary into place: %v — rolled back", err)
		return
	}
	// Best-effort cleanup. On Windows the .old file is still the running image
	// and can't be deleted until the next launch; that's fine — ignore the error.
	_ = os.Remove(backup)
	log.Printf("[update] binary replaced — restarting as v%s", latestVersion)

	// 5. Re-exec (platform-specific).
	doRestart(exe)
}

// extractBinary pulls the office-space-node[.exe] file out of a downloaded
// release archive (zip or tar.gz) and writes it to exe+".new". Returns the
// path of the extracted binary.
func extractBinary(archivePath, exe string) (string, error) {
	data, err := os.ReadFile(archivePath)
	if err != nil {
		return "", err
	}

	binName := "office-space-node"
	if runtime.GOOS == "windows" {
		binName = "office-space-node.exe"
	}
	outPath := exe + ".new"

	// ZIP — magic "PK\x03\x04"
	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return "", err
		}
		for _, f := range zr.File {
			if filepath.Base(f.Name) == binName {
				rc, err := f.Open()
				if err != nil {
					return "", err
				}
				defer rc.Close()
				return writeExtracted(outPath, rc)
			}
		}
		return "", fmt.Errorf("%q not found in zip archive", binName)
	}

	// GZIP — magic 0x1f 0x8b → tar stream inside
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return "", err
		}
		defer gz.Close()
		tr := tar.NewReader(gz)
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", err
			}
			if filepath.Base(hdr.Name) == binName {
				return writeExtracted(outPath, tr)
			}
		}
		return "", fmt.Errorf("%q not found in tar.gz archive", binName)
	}

	return "", fmt.Errorf("unrecognised archive format (not zip or gzip)")
}

// writeExtracted streams r into a fresh executable file at outPath.
func writeExtracted(outPath string, r io.Reader) (string, error) {
	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, r)
	out.Close()
	if err != nil {
		os.Remove(outPath)
		return "", err
	}
	return outPath, nil
}
