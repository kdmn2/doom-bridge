package bmm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// SavesClient talks to the server's writable saves API (/saves/v1, see the server's
// docs/SAVES_API.md). It uses its own token, never the read-only catalog token.
type SavesClient struct {
	Base  string
	Token string
	HTTP  *http.Client
}

func NewSaves(base, token string) *SavesClient {
	return &SavesClient{Base: strings.TrimRight(base, "/"), Token: token, HTTP: &http.Client{Timeout: 60 * time.Second}}
}

// SaveItem is one stored file as the server lists it.
type SaveItem struct {
	Scope      string `json:"scope"`
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
	ModifiedAt string `json:"modifiedAt"`
	Version    int64  `json:"version"`
}

// SaveDevice is a device that has files on the server.
type SaveDevice struct {
	DeviceID     string `json:"deviceId"`
	FileCount    int    `json:"fileCount"`
	LastUploadAt string `json:"lastUploadAt"`
}

// ErrPrecondition means the server's copy changed since the version the caller sent.
var ErrPrecondition = errors.New("the file changed on the server")

func (c *SavesClient) fileURL(device, scope, path string) string {
	segs := strings.Split(path, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return c.Base + "/saves/v1/devices/" + url.PathEscape(device) + "/files/" + url.PathEscape(scope) + "/" + strings.Join(segs, "/")
}

func (c *SavesClient) do(ctx context.Context, method, u string, body []byte, hdr map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	return c.HTTP.Do(req)
}

func savesError(resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	e := &APIError{Status: resp.StatusCode, Detail: http.StatusText(resp.StatusCode)}
	var p struct{ Code, Detail string }
	if json.Unmarshal(b, &p) == nil && p.Code != "" {
		e.Code, e.Detail = p.Code, p.Detail
	}
	if resp.StatusCode == http.StatusUnauthorized {
		e.Detail = "saves token rejected or missing"
	}
	if resp.StatusCode == http.StatusNotFound && e.Code == "" {
		e.Detail = "the saves API is not enabled on the server"
	}
	return e
}

// Devices lists the devices that have stored files.
func (c *SavesClient) Devices(ctx context.Context) ([]SaveDevice, error) {
	resp, err := c.do(ctx, http.MethodGet, c.Base+"/saves/v1/devices", nil, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, savesError(resp)
	}
	var out struct{ Items []SaveDevice }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// List returns a device's current files.
func (c *SavesClient) List(ctx context.Context, device string) ([]SaveItem, error) {
	resp, err := c.do(ctx, http.MethodGet, c.Base+"/saves/v1/devices/"+url.PathEscape(device)+"/files", nil, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, savesError(resp)
	}
	var out struct{ Items []SaveItem }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// Get downloads a file's bytes.
func (c *SavesClient) Get(ctx context.Context, device, scope, path string) ([]byte, error) {
	resp, err := c.do(ctx, http.MethodGet, c.fileURL(device, scope, path), nil, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, savesError(resp)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 9<<20))
}

// Put uploads data. ifVersion 0 creates (the file must not exist); otherwise it replaces
// exactly that version. It returns the new version, or ErrPrecondition.
func (c *SavesClient) Put(ctx context.Context, device, scope, path string, data []byte, modified time.Time, ifVersion int64) (int64, error) {
	sum := sha256.Sum256(data)
	h := map[string]string{
		"X-Content-SHA256": hex.EncodeToString(sum[:]),
		"X-Modified-At":    modified.UTC().Format(time.RFC3339),
		"Content-Type":     "application/octet-stream",
	}
	if ifVersion == 0 {
		h["If-None-Match"] = "*"
	} else {
		h["If-Match"] = fmt.Sprintf(`"%d"`, ifVersion)
	}
	resp, err := c.do(ctx, http.MethodPut, c.fileURL(device, scope, path), data, h)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusPreconditionFailed {
		return 0, ErrPrecondition
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return 0, savesError(resp)
	}
	v, _ := strconv.ParseInt(resp.Header.Get("X-Dwm-Version"), 10, 64)
	return v, nil
}
