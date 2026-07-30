package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Version is injected at build time via -ldflags "-X main.Version=<tag>".
// Falls back to "dev" for un-tagged local builds. Reported to the API on
// register/heartbeat and used by the self-update check to decide if a newer
// release is available.
var Version = "dev"

// Config holds all runtime configuration resolved from flags and environment variables.
// Flags take precedence over env vars; env vars provide defaults.
type Config struct {
	OrgKey        string // OFFICE_SPACE_ORG_KEY - org API key for Zashiron authentication
	AdminKey      string // OFFICE_SPACE_ADMIN_KEY - key required on /admin/* endpoints
	Mode          string // primary | branch
	PrimaryURL    string // WebSocket URL of primary node (branch mode only)
	Host          string // advertised hostname/IP reported to Zashiron API
	Port          int    // WebSocket server port (default 47825)
	MgmtPort      int    // management HTTP port (default 47826)
	APIURL        string // Zashiron API base URL
	LicenseFile   string // path to .zlic file for air-gapped mode (empty = online mode)
	NodeIDFile    string // file used to persist node UUID across restarts
	Version       string // binary version string reported to the API
	ConfigFile    string // path to config.json (UI-editable persisted config)
	DisableUpdate bool   // when true, never self-update (managed by Enclave Node Space)
}

// configFileShape is the JSON persisted by the Enclave Node Space UI. Any field
// left empty is ignored so it doesn't clobber an env/flag-provided value.
type configFileShape struct {
	OrgKey      string `json:"orgKey"`
	AdminKey    string `json:"adminKey"`
	Mode        string `json:"mode"`
	PrimaryURL  string `json:"primaryUrl"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	MgmtPort    int    `json:"mgmtPort"`
	APIURL      string `json:"apiUrl"`
	LicenseFile string `json:"licenseFile"`
	NodeIDFile  string `json:"nodeIdFile"`
}

// applyConfigFile overlays values from config.json onto cfg. UI-persisted values
// win over env/flag defaults so "edit in the UI + restart" actually takes effect.
func applyConfigFile(cfg *Config) {
	var f configFileShape
	if readJSONFile(cfg.ConfigFile, &f) != nil {
		return // no file yet - first run
	}
	if f.OrgKey != "" {
		cfg.OrgKey = f.OrgKey
	}
	if f.AdminKey != "" {
		cfg.AdminKey = f.AdminKey
	}
	if f.Mode != "" {
		cfg.Mode = f.Mode
	}
	if f.PrimaryURL != "" {
		cfg.PrimaryURL = f.PrimaryURL
	}
	if f.Host != "" {
		cfg.Host = f.Host
	}
	if f.Port != 0 {
		cfg.Port = f.Port
	}
	if f.MgmtPort != 0 {
		cfg.MgmtPort = f.MgmtPort
	}
	if f.APIURL != "" {
		cfg.APIURL = f.APIURL
	}
	if f.LicenseFile != "" {
		cfg.LicenseFile = f.LicenseFile
	}
	if f.NodeIDFile != "" {
		cfg.NodeIDFile = f.NodeIDFile
	}
}

// saveConfigFile persists the current editable config to config.json so it
// survives a restart. Called by the web API's PUT /api/config handler.
func saveConfigFile(cfg *Config) error {
	f := configFileShape{
		OrgKey:      cfg.OrgKey,
		AdminKey:    cfg.AdminKey,
		Mode:        cfg.Mode,
		PrimaryURL:  cfg.PrimaryURL,
		Host:        cfg.Host,
		Port:        cfg.Port,
		MgmtPort:    cfg.MgmtPort,
		APIURL:      cfg.APIURL,
		LicenseFile: cfg.LicenseFile,
		NodeIDFile:  cfg.NodeIDFile,
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if dir := filepath.Dir(cfg.ConfigFile); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	return os.WriteFile(cfg.ConfigFile, b, 0o644)
}

func parseConfig() *Config {
	cfg := &Config{}

	flag.StringVar(&cfg.OrgKey, "org-key", envStr("OFFICE_SPACE_ORG_KEY", ""), "Organisation API key")
	flag.StringVar(&cfg.AdminKey, "admin-key", envStr("OFFICE_SPACE_ADMIN_KEY", ""), "Admin key for /admin/* endpoints")
	flag.StringVar(&cfg.Mode, "mode", envStr("OFFICE_SPACE_MODE", "primary"), "Node mode: primary | branch")
	flag.StringVar(&cfg.PrimaryURL, "primary-url", envStr("OFFICE_SPACE_PRIMARY_URL", ""), "Primary WebSocket URL (branch mode only)")
	flag.StringVar(&cfg.Host, "host", envStr("OFFICE_SPACE_HOST", ""), "Advertised hostname/IP for this node")
	flag.IntVar(&cfg.Port, "port", envInt("OFFICE_SPACE_PORT", 47825), "WebSocket server port")
	flag.IntVar(&cfg.MgmtPort, "mgmt-port", envInt("OFFICE_SPACE_MGMT_PORT", 47826), "Management HTTP port")
	flag.StringVar(&cfg.APIURL, "api-url", envStr("OFFICE_SPACE_API_URL", "https://zashiron.org"), "Zashiron API base URL")
	flag.StringVar(&cfg.LicenseFile, "license-file", envStr("OFFICE_SPACE_LICENSE_FILE", ""), "Path to .zlic file (air-gapped mode)")
	flag.StringVar(&cfg.NodeIDFile, "node-id-file", envStr("OFFICE_SPACE_NODE_ID_FILE", "node-id"), "Path to persist node UUID")
	flag.StringVar(&cfg.ConfigFile, "config-file", envStr("OFFICE_SPACE_CONFIG_FILE", "config.json"), "Path to UI-editable config.json")
	flag.BoolVar(&cfg.DisableUpdate, "disable-update", envBool("OFFICE_SPACE_DISABLE_UPDATE", false), "Disable self-update (managed externally, e.g. by Enclave Node Space)")
	flag.StringVar(&cfg.Version, "version-string", Version, "Version string reported to the API")

	showVersion := flag.Bool("version", false, "Print version and exit")

	flag.Parse()

	if *showVersion {
		fmt.Println("office-space-node", Version)
		os.Exit(0)
	}

	// Overlay any UI-persisted config.json on top of env/flag defaults.
	applyConfigFile(cfg)
	return cfg
}

func envStr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
