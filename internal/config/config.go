package config

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Listen          string
	TailnetPort     string
	TailscaleSocket string
	StateDir        string

	RPID    string
	Origins []string
	Admins  []string

	TextfileOut string
	ShowVersion bool

	AppleTeamID   string
	AppleBundleID string

	BunnyStorageZone     string
	BunnyStoragePassword string
	BunnyStorageRegion   string
	BunnyAPIKey          string
	BunnyPullZoneID      int64
	BunnyLinkURL         string
	BunnyS3AccessKey      string
	BunnyS3SecretKey      string
	BunnyFilesStorageZone string
	BunnyFilesHostname    string
	BunnyTokenAuthKey     string
	MaxUploadBytes        int64
}

func Parse(args []string) (*Config, error) {
	c := &Config{}
	fs := flag.NewFlagSet("spola", flag.ContinueOnError)

	fs.StringVar(&c.Listen, "listen", envOr("SPOLA_LISTEN", "127.0.0.1:8090"), "address for the loopback listener")
	fs.StringVar(&c.TailnetPort, "tailnet-port", envOr("SPOLA_TAILNET_PORT", "8091"), "port for the tailnet listener (empty disables)")
	fs.StringVar(&c.TailscaleSocket, "tailscale-socket", envOr("TAILSCALE_SOCKET", "/var/run/tailscale/tailscaled.sock"), "tailscaled local API socket")
	fs.StringVar(&c.StateDir, "state-dir", envOr("SPOLA_STATE_DIR", "/var/lib/spola"), "directory for database, passkeys and state")
	fs.StringVar(&c.RPID, "rp-id", envOr("SPOLA_RP_ID", ""), "passkey relying party id; must match the site hostname")
	origins := fs.String("origins", envOr("SPOLA_ORIGINS", ""), "comma-separated allowed origins for passkeys")
	admins := fs.String("admins", envOr("SPOLA_ADMINS", ""), "comma-separated Tailscale logins allowed to make changes")
	fs.StringVar(&c.TextfileOut, "textfile-out", envOr("SPOLA_TEXTFILE_OUT", ""), "path for Prometheus textfile export")
	fs.BoolVar(&c.ShowVersion, "version", false, "print the version and exit")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	c.Origins = splitList(*origins)
	c.Admins = splitList(*admins)

	c.AppleTeamID = envOr("SPOLA_APPLE_TEAM_ID", "")
	c.AppleBundleID = envOr("SPOLA_APPLE_BUNDLE_ID", "com.example.spola")

	c.BunnyStorageZone = envOr("BUNNY_STORAGE_ZONE", "")
	c.BunnyStoragePassword = envOr("BUNNY_STORAGE_PASSWORD", "")
	c.BunnyStorageRegion = envOr("BUNNY_STORAGE_REGION", "la")
	c.BunnyAPIKey = envOr("BUNNY_API_KEY", "")
	c.BunnyPullZoneID, _ = strconv.ParseInt(envOr("BUNNY_PULL_ZONE_ID", "0"), 10, 64)
	c.BunnyLinkURL = envOr("BUNNY_LINK_URL", "")
	c.BunnyS3AccessKey = envOr("BUNNY_S3_ACCESS_KEY", "")
	c.BunnyS3SecretKey = envOr("BUNNY_S3_SECRET_KEY", "")
	c.BunnyFilesStorageZone = envOr("BUNNY_FILES_STORAGE_ZONE", "")
	c.BunnyFilesHostname = envOr("BUNNY_FILES_HOSTNAME", "")
	c.BunnyTokenAuthKey = envOr("BUNNY_TOKEN_AUTH_KEY", "")
	c.MaxUploadBytes, _ = strconv.ParseInt(envOr("SPOLA_MAX_UPLOAD_BYTES", "1073741824"), 10, 64)

	if c.RPID == "" {
		return nil, fmt.Errorf("--rp-id is required for passkeys to work")
	}

	return c, nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
