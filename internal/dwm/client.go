// Package dwm is a minimal read-only client for the Doom WAD Manager /api/v1.
package dwm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	Base  string
	Token string
	HTTP  *http.Client
}

func New(base, token string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), Token: token, HTTP: &http.Client{Timeout: 0}}
}

// APIError is a non-2xx answer from the server.
type APIError struct {
	Status int
	Code   string
	Detail string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("server answered %d %s: %s", e.Status, e.Code, e.Detail)
	}
	return fmt.Sprintf("server answered %d %s", e.Status, e.Detail)
}

type Collection struct {
	CollectionID string   `json:"collectionId"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	PackageIDs   []string `json:"packageIds"`
}

type Package struct {
	PackageID       string   `json:"packageId"`
	Title           string   `json:"title"`
	Authors         []string `json:"authors"`
	Summary         string   `json:"summary"`
	Description     string   `json:"description"`
	Categories      []string `json:"categories"` // taxonomy IDs
	Tags            []string `json:"tags"`       // taxonomy IDs
	Games           []string `json:"games"`
	Ports           []string `json:"ports"`
	LatestReleaseID *string  `json:"latestReleaseId"`
	Releases        []struct {
		ReleaseID string `json:"releaseId"`
		Version   string `json:"version"`
	} `json:"releases"` // published releases, newest first
}

type Iwad struct {
	GameID        string   `json:"gameId"`
	Title         string   `json:"title"`
	Commercial    bool     `json:"commercial"`
	TrustedSha256 []string `json:"trustedSha256"`
	FileID        string   `json:"fileId"`
	Size          int64    `json:"size"`
	Sha256        string   `json:"sha256"`
}

type LoadEntry struct {
	Position  int    `json:"position"`
	ReleaseID string `json:"releaseId"`
	FileID    string `json:"fileId"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Size      int64  `json:"size"`
	Sha256    string `json:"sha256"`
}

type Manifest struct {
	RootReleaseID string      `json:"rootReleaseId"`
	Iwad          *Iwad       `json:"iwad"`
	LoadOrder     []LoadEntry `json:"loadOrder"`
}

func (c *Client) newRequest(ctx context.Context, path string, q url.Values) (*http.Request, error) {
	u := c.Base + "/api/v1" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/json")
	return req, nil
}

func apiError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	e := &APIError{Status: resp.StatusCode, Detail: strings.TrimSpace(http.StatusText(resp.StatusCode))}
	var p struct{ Code, Detail string }
	if json.Unmarshal(body, &p) == nil && p.Code != "" {
		e.Code, e.Detail = p.Code, p.Detail
	}
	if resp.StatusCode == http.StatusUnauthorized {
		e.Detail = "token rejected or missing"
	}
	return e
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := c.newRequest(ctx, path, q)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return apiError(resp)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out)
}

// Collections lists every collection with its package IDs.
func (c *Client) Collections(ctx context.Context) ([]Collection, error) {
	for attempt := 0; attempt < 3; attempt++ {
		var all []Collection
		cursor := ""
		stale := false
		for {
			q := url.Values{"limit": {"200"}}
			if cursor != "" {
				q.Set("cursor", cursor)
			}
			var page struct {
				Items      []Collection `json:"items"`
				NextCursor *string      `json:"nextCursor"`
			}
			if err := c.get(ctx, "/collections", q, &page); err != nil {
				if ae, ok := err.(*APIError); ok && ae.Code == "cursor_stale" {
					stale = true
					break
				}
				return nil, err
			}
			all = append(all, page.Items...)
			if page.NextCursor == nil || *page.NextCursor == "" {
				return all, nil
			}
			cursor = *page.NextCursor
		}
		if !stale {
			break
		}
	}
	return nil, fmt.Errorf("catalog kept changing while listing collections; try again")
}

func (c *Client) Package(ctx context.Context, id string) (*Package, error) {
	var p Package
	if err := c.get(ctx, "/packages/"+url.PathEscape(id), nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// Named is one taxonomy entry.
type Named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Taxonomy maps category, tag, game and port IDs to display names.
type Taxonomy struct {
	Categories []Named `json:"categories"`
	Tags       []Named `json:"tags"`
	Games      []Named `json:"games"`
	Ports      []Named `json:"ports"`
}

// Release is the part of a release's detail the bridge shows to the player.
type Release struct {
	ReleaseID string `json:"releaseId"`
	Version   string `json:"version"`
	Notes     string `json:"notes"`
}

func (c *Client) Taxonomy(ctx context.Context) (*Taxonomy, error) {
	var t Taxonomy
	if err := c.get(ctx, "/taxonomy", nil, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (c *Client) Release(ctx context.Context, id string) (*Release, error) {
	var r Release
	if err := c.get(ctx, "/releases/"+url.PathEscape(id), nil, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (c *Client) Manifest(ctx context.Context, releaseID string) (*Manifest, error) {
	var m Manifest
	if err := c.get(ctx, "/releases/"+url.PathEscape(releaseID)+"/manifest", nil, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// OpenFile starts a download of fileID at offset; the caller closes the body.
// The returned bool is true when the server honoured the offset (206).
func (c *Client) OpenFile(ctx context.Context, fileID string, offset int64) (io.ReadCloser, bool, error) {
	req, err := c.newRequest(ctx, "/files/"+url.PathEscape(fileID), nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Del("Accept")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, false, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp.Body, false, nil
	case http.StatusPartialContent:
		return resp.Body, true, nil
	}
	defer resp.Body.Close()
	return nil, false, apiError(resp)
}
