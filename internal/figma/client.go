package figma

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the Figma REST API root.
const DefaultBaseURL = "https://api.figma.com"

// maxURLLen keeps one request under common proxy URL limits; ids beyond it
// go into the next request.
const maxURLLen = 2000

// Client fetches nodes from the Figma REST API with an on-disk cache keyed
// by file version, so an unchanged file costs one cheap version request.
type Client struct {
	BaseURL  string
	Token    string
	HTTP     *http.Client
	CacheDir string // empty = no cache
	Refresh  bool   // ignore cached nodes
	Sleep    func(time.Duration)
}

// NewClient reads the token from FIGMA_TOKEN and caches under the user
// cache directory.
func NewClient() (*Client, error) {
	token := strings.TrimSpace(os.Getenv("FIGMA_TOKEN"))
	if token == "" {
		return nil, errors.New("figma: FIGMA_TOKEN is not set (a personal access token from Figma settings)")
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, fmt.Errorf("figma: no user cache dir: %w", err)
	}
	return &Client{
		BaseURL:  DefaultBaseURL,
		Token:    token,
		HTTP:     &http.Client{Timeout: 60 * time.Second},
		CacheDir: filepath.Join(dir, "plumb"),
		Sleep:    time.Sleep,
	}, nil
}

// FetchResult is a merged nodes response plus where it came from.
type FetchResult struct {
	Response *NodesResponse
	Cache    string // "hit", "miss" or "partial"
}

// Fetch returns the requested nodes of a file.
func (c *Client) Fetch(ctx context.Context, key string, ids []string) (*FetchResult, error) {
	version, err := c.version(ctx, key)
	if err != nil {
		return nil, err
	}
	resp := &NodesResponse{Version: version, Nodes: map[string]*NodeEntry{}}
	var missing []string
	for _, id := range ids {
		if entry, ok := c.cached(key, id, version); ok && !c.Refresh {
			resp.Nodes[id] = entry
		} else {
			missing = append(missing, id)
		}
	}
	for _, chunk := range chunkIDs(c.BaseURL, key, missing) {
		part, err := c.nodes(ctx, key, chunk)
		if err != nil {
			return nil, err
		}
		for _, id := range chunk {
			entry := part.Nodes[id]
			if entry == nil || entry.Document == nil {
				return nil, fmt.Errorf("figma: node %s not found in file %s", id, key)
			}
			resp.Nodes[id] = entry
			c.store(key, id, version, entry)
		}
		if resp.Name == "" {
			resp.Name = part.Name
		}
	}
	state := "hit"
	switch {
	case len(missing) == len(ids):
		state = "miss"
	case len(missing) > 0:
		state = "partial"
	}
	return &FetchResult{Response: resp, Cache: state}, nil
}

func (c *Client) version(ctx context.Context, key string) (string, error) {
	var body struct {
		Version string `json:"version"`
	}
	if err := c.get(ctx, "/v1/files/"+url.PathEscape(key)+"?depth=1", &body); err != nil {
		return "", err
	}
	return body.Version, nil
}

func (c *Client) nodes(ctx context.Context, key string, ids []string) (*NodesResponse, error) {
	var body NodesResponse
	path := "/v1/files/" + url.PathEscape(key) + "/nodes?ids=" + url.QueryEscape(strings.Join(ids, ","))
	if err := c.get(ctx, path, &body); err != nil {
		return nil, err
	}
	return &body, nil
}

// get performs one GET. A 429 is retried once after Retry-After.
func (c *Client) get(ctx context.Context, path string, out any) error {
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("X-Figma-Token", c.Token)
		res, err := c.HTTP.Do(req)
		if err != nil {
			return fmt.Errorf("figma: %w", err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			return fmt.Errorf("figma: reading response: %w", err)
		}
		if res.StatusCode == http.StatusTooManyRequests {
			wait := retryAfter(res.Header.Get("Retry-After"))
			if attempt == 0 {
				c.Sleep(wait)
				continue
			}
			return fmt.Errorf("figma: rate limited (429); retry after %s", wait)
		}
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("figma: GET %s: HTTP %d: %s", strings.SplitN(path, "?", 2)[0], res.StatusCode, strings.TrimSpace(string(body)))
		}
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("figma: decoding response: %w", err)
		}
		return nil
	}
}

func retryAfter(h string) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(h)); err == nil && s >= 0 {
		return time.Duration(s) * time.Second
	}
	return 60 * time.Second
}

// chunkIDs splits ids so that every nodes URL stays under maxURLLen.
func chunkIDs(base, key string, ids []string) [][]string {
	prefix := len(base) + len("/v1/files/") + len(url.PathEscape(key)) + len("/nodes?ids=")
	var chunks [][]string
	var cur []string
	size := prefix
	for _, id := range ids {
		n := len(url.QueryEscape(id)) + len("%2C")
		if len(cur) > 0 && size+n > maxURLLen {
			chunks = append(chunks, cur)
			cur, size = nil, prefix
		}
		cur = append(cur, id)
		size += n
	}
	if len(cur) > 0 {
		chunks = append(chunks, cur)
	}
	return chunks
}

func (c *Client) cachePath(key, id, version string) string {
	safe := strings.NewReplacer(":", "-", ";", "_", "/", "_").Replace(id)
	return filepath.Join(c.CacheDir, key, safe+"@"+version+".json")
}

func (c *Client) cached(key, id, version string) (*NodeEntry, bool) {
	if c.CacheDir == "" || version == "" {
		return nil, false
	}
	data, err := os.ReadFile(c.cachePath(key, id, version))
	if err != nil {
		return nil, false
	}
	var entry NodeEntry
	if json.Unmarshal(data, &entry) != nil || entry.Document == nil {
		return nil, false
	}
	return &entry, true
}

// store writes a node to the cache. A cache write failure only costs a
// refetch next time, so it is not an error.
func (c *Client) store(key, id, version string, entry *NodeEntry) {
	if c.CacheDir == "" || version == "" {
		return
	}
	p := c.cachePath(key, id, version)
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	if data, err := json.Marshal(entry); err == nil {
		_ = os.WriteFile(p, data, 0o644)
	}
}

// LoadFile reads a saved nodes response (the body of GET /v1/files/:key/nodes).
func LoadFile(path string) (*NodesResponse, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var resp NodesResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("figma: %s is not a nodes response: %w", path, err)
	}
	if len(resp.Nodes) == 0 {
		return nil, fmt.Errorf("figma: %s has no nodes", path)
	}
	return &resp, nil
}

// ParseRef parses "<key>:<id>[,<id>...]" or a Figma URL with a node-id
// query parameter.
func ParseRef(ref string) (string, []string, error) {
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		u, err := url.Parse(ref)
		if err != nil {
			return "", nil, err
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 || (parts[0] != "file" && parts[0] != "design") {
			return "", nil, fmt.Errorf("figma: %q is not a Figma file URL", ref)
		}
		node := strings.ReplaceAll(u.Query().Get("node-id"), "-", ":")
		if node == "" {
			return "", nil, fmt.Errorf("figma: URL has no node-id")
		}
		return parts[1], []string{node}, nil
	}
	key, rest, ok := strings.Cut(ref, ":")
	if !ok || key == "" || rest == "" {
		return "", nil, fmt.Errorf("figma: expected <file-key>:<node-id>, got %q", ref)
	}
	var ids []string
	for _, id := range strings.Split(rest, ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	return key, ids, nil
}
