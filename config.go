package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
)

// Version is injected at build time via -ldflags "-X main.Version=<tag>".
// Falls back to "dev" for un-tagged local builds. Reported to the API on
// register/heartbeat and used by the self-update check to decide if a newer
// release is available.
var Version = "dev"

// Config holds all runtime configuration resolved from flags and environment variables.
// Flags take precedence over env vars; env vars provide defaults.
type Config struct {
	OrgKey      string // OFFICE_SPACE_ORG_KEY — org API key for Zashiron authentication
	AdminKey    string // OFFICE_SPACE_ADMIN_KEY — key required on /admin/* endpoints
	Mode        string // primary | branch
	PrimaryURL  string // WebSocket URL of primary node (branch mode only)
	Host        string // advertised hostname/IP reported to Zashiron API
	Port        int    // WebSocket server port (default 47825)
	MgmtPort    int    // management HTTP port (default 47826)
	APIURL      string // Zashiron API base URL
	LicenseFile string // path to .zlic file for air-gapped mode (empty = online mode)
	NodeIDFile  string // file used to persist node UUID across restarts
	Version     string // binary version string reported to the API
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
	flag.StringVar(&cfg.Version, "version-string", Version, "Version string reported to the API")

	showVersion := flag.Bool("version", false, "Print version and exit")

	flag.Parse()

	if *showVersion {
		fmt.Println("office-space-node", Version)
		os.Exit(0)
	}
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
