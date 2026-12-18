package bunny

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

// PurgeClient invalidates cached objects on a Bunny pull zone.
type PurgeClient struct {
	apiKey     string
	pullZoneID int64
	http       *http.Client
	log        *slog.Logger
}

func NewPurgeClient(apiKey string, pullZoneID int64, log *slog.Logger) *PurgeClient {
	return &PurgeClient{
		apiKey:     apiKey,
		pullZoneID: pullZoneID,
		http:       &http.Client{Timeout: 15 * time.Second},
		log:        log,
	}
}

// PurgeURL invalidates a single URL on the pull zone.
func (c *PurgeClient) PurgeURL(target string) error {
	endpoint := fmt.Sprintf("https://api.bunny.net/pullzone/%d/purgeCache?url=%s",
		c.pullZoneID, url.QueryEscape(target))

	req, err := http.NewRequest(http.MethodPost, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("AccessKey", c.apiKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("purge %s: %w", target, err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("purge: 401 — the API key is wrong or lacks pull zone permissions")
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("purge %s: HTTP %d", target, resp.StatusCode)
	}
	c.log.Debug("cache purged", "url", target)
	return nil
}
