package bunny

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// StorageClient talks to a Bunny Storage zone using the zone's own password.
// The password is not the account API key — a bad key returns a bare 401 with
// an empty body, which is the first thing people hit.
type StorageClient struct {
	zone     string
	password string
	baseURL  string
	http     *http.Client
	log      *slog.Logger
}

func NewStorageClient(zone, password, region string, log *slog.Logger) *StorageClient {
	if region == "" {
		region = "la"
	}
	return &StorageClient{
		zone:     zone,
		password: password,
		baseURL:  "https://" + region + ".storage.bunnycdn.com",
		http:     &http.Client{Timeout: 30 * time.Second},
		log:      log,
	}
}

// objectURL builds the full URL for an object path, percent-encoding each
// segment. Spaces in object names break curl and many HTTP clients outright.
func (c *StorageClient) objectURL(path string) string {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	encoded := make([]string, len(parts))
	for i, p := range parts {
		encoded[i] = url.PathEscape(p)
	}
	return c.baseURL + "/" + c.zone + "/" + strings.Join(encoded, "/")
}

// WriteJSON PUTs a JSON-encoded object into the storage zone.
func (c *StorageClient) WriteJSON(path string, data any) error {
	body, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	req, err := http.NewRequest(http.MethodPut, c.objectURL(path), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("AccessKey", c.password)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("storage PUT %s: %w", path, err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("storage PUT %s: 401 — the storage zone password is wrong or missing", path)
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("storage PUT %s: HTTP %d", path, resp.StatusCode)
	}
	c.log.Debug("storage write", "path", path, "bytes", len(body))
	return nil
}

// DeleteObject removes an object from the storage zone.
func (c *StorageClient) DeleteObject(path string) error {
	req, err := http.NewRequest(http.MethodDelete, c.objectURL(path), nil)
	if err != nil {
		return err
	}
	req.Header.Set("AccessKey", c.password)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("storage DELETE %s: %w", path, err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("storage DELETE %s: 401 — the storage zone password is wrong or missing", path)
	}
	if resp.StatusCode/100 != 2 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("storage DELETE %s: HTTP %d", path, resp.StatusCode)
	}
	c.log.Debug("storage delete", "path", path)
	return nil
}

// HeadObject returns the size and ETag of an object.
// Bunny Storage does not support HEAD, so we use a ranged GET instead.
func (c *StorageClient) HeadObject(path string) (size int64, etag string, err error) {
	req, err := http.NewRequest(http.MethodGet, c.objectURL(path), nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("AccessKey", c.password)
	req.Header.Set("Range", "bytes=0-0")

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("storage HEAD %s: %w", path, err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode == http.StatusUnauthorized {
		return 0, "", fmt.Errorf("storage HEAD %s: 401 — the storage zone password is wrong or missing", path)
	}
	if resp.StatusCode == http.StatusNotFound {
		return 0, "", fmt.Errorf("storage HEAD %s: not found", path)
	}
	if resp.StatusCode/100 != 2 {
		return 0, "", fmt.Errorf("storage HEAD %s: HTTP %d", path, resp.StatusCode)
	}

	if cr := resp.Header.Get("Content-Range"); cr != "" {
		if i := strings.LastIndex(cr, "/"); i >= 0 {
			size, _ = strconv.ParseInt(cr[i+1:], 10, 64)
		}
	}
	if size == 0 {
		size, _ = strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
	}
	etag = resp.Header.Get("ETag")
	return size, etag, nil
}
