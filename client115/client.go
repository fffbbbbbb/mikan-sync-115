package client115

import (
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

type Client struct {
	cookie string
	http   *http.Client
}

func NewClient(cookie string) *Client {
	return &Client{
		cookie: cookie,
		http: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Client) newRequest(method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", c.cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return req, nil
}

func (c *Client) doRequest(req *http.Request) ([]byte, int, error) {
	slog.Debug("115 request", "method", req.Method, "url", req.URL.String())

	resp, err := c.http.Do(req)
	if err != nil {
		slog.Error("115 request failed", "method", req.Method, "url", req.URL.String(), "error", err)
		return nil, 0, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		slog.Error("115 read body failed", "method", req.Method, "url", req.URL.String(), "status", resp.StatusCode, "error", err)
		return nil, resp.StatusCode, fmt.Errorf("read body failed: %w", err)
	}

	slog.Debug("115 response", "method", req.Method, "url", req.URL.String(), "status", resp.StatusCode, "body", string(body))
	return body, resp.StatusCode, nil
}

// errnoToInt converts the errno field which 115 may return as int or string.
func errnoToInt(v interface{}) int {
	switch val := v.(type) {
	case float64:
		return int(val)
	case string:
		if val == "" {
			return 0
		}
		n, _ := strconv.Atoi(val)
		return n
	case nil:
		return 0
	default:
		return 0
	}
}

// baseResp is the common part of 115 API responses.
type baseResp struct {
	State   bool        `json:"state"`
	ErrNo   interface{} `json:"errno"`
	ErrText string      `json:"error"`
}

func (r *baseResp) errCode() int  { return errnoToInt(r.ErrNo) }
func (r *baseResp) ok() bool      { return r.State || r.errCode() == 0 }

// --- ListDir ---

type DirItem struct {
	CID   string `json:"cid"`
	Name  string `json:"name"`
	IsDir bool   `json:"isdir"`
	Size  int64  `json:"size"`
}

type ListDirResp struct {
	baseResp
	Data []DirItem `json:"data"`
}

func (c *Client) ListDir(cid string) ([]DirItem, error) {
	u := fmt.Sprintf("https://webapi.115.com/files?aid=1&cid=%s&o=user_ptime&asc=0&offset=0&show_dir=1&snap=0&natsort=1&format=json", cid)
	req, err := c.newRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}

	body, _, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}

	var result ListDirResp
	if err := json.Unmarshal(body, &result); err != nil {
		slog.Error("115 ListDir parse failed", "cid", cid, "body", string(body), "error", err)
		return nil, fmt.Errorf("failed to parse list dir response: %w", err)
	}
	if !result.ok() {
		slog.Error("115 ListDir error", "cid", cid, "errno", result.errCode(), "error", result.ErrText)
		return nil, fmt.Errorf("list dir error: %s (errno=%d)", result.ErrText, result.errCode())
	}
	slog.Info("115 ListDir ok", "cid", cid, "count", len(result.Data))
	return result.Data, nil
}

// --- CreateDir ---

type CreateDirResp struct {
	baseResp
	CID string `json:"cid"`
}

func (c *Client) CreateDir(parentCID, name string) (string, error) {
	u := "https://webapi.115.com/files/add"
	data := url.Values{}
	data.Set("pid", parentCID)
	data.Set("cname", name)

	req, err := c.newRequest("POST", u, strings.NewReader(data.Encode()))
	if err != nil {
		return "", err
	}

	body, _, err := c.doRequest(req)
	if err != nil {
		return "", err
	}

	var result CreateDirResp
	if err := json.Unmarshal(body, &result); err != nil {
		slog.Error("115 CreateDir parse failed", "parent", parentCID, "name", name, "body", string(body), "error", err)
		return "", fmt.Errorf("failed to parse create dir response: %w", err)
	}
	if !result.ok() {
		slog.Error("115 CreateDir error", "parent", parentCID, "name", name, "errno", result.errCode(), "error", result.ErrText)
		return "", fmt.Errorf("create dir error: %s (errno=%d)", result.ErrText, result.errCode())
	}
	slog.Info("115 CreateDir ok", "parent", parentCID, "name", name, "cid", result.CID)
	return result.CID, nil
}

// --- EnsureDir ---

func (c *Client) EnsureDir(parentCID, name string) (string, error) {
	slog.Info("115 EnsureDir", "parent", parentCID, "name", name)
	items, err := c.ListDir(parentCID)
	if err != nil {
		return "", fmt.Errorf("list dir failed: %w", err)
	}
	for _, item := range items {
		if item.IsDir && item.Name == name {
			slog.Info("115 EnsureDir found existing", "name", name, "cid", item.CID)
			return item.CID, nil
		}
	}
	slog.Info("115 EnsureDir not found, creating", "name", name)
	cid, err := c.CreateDir(parentCID, name)
	if err != nil {
		return "", fmt.Errorf("create dir failed: %w", err)
	}
	return cid, nil
}

// --- AddOfflineTask ---

type OfflineResp struct {
	baseResp
	Status int `json:"status"`
}

func (c *Client) AddOfflineTask(magnet, cid string) error {
	magnetShort := magnet
	if idx := strings.Index(magnet, "&tr="); idx > 0 {
		magnetShort = magnet[:idx]
	}
	slog.Info("115 AddOfflineTask", "cid", cid, "magnet", magnetShort)

	u := "https://115.com/web/lixian/?ct=lixian&ac=add_task_url"
	data := url.Values{}
	data.Set("url", magnet)
	data.Set("savepath", "")
	data.Set("wp_path_id", cid)

	req, err := c.newRequest("POST", u, strings.NewReader(data.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	body, statusCode, err := c.doRequest(req)
	if err != nil {
		return err
	}

	var result OfflineResp
	if err := json.Unmarshal(body, &result); err != nil {
		slog.Error("115 AddOfflineTask parse failed", "cid", cid, "status", statusCode, "body", string(body), "error", err)
		return fmt.Errorf("failed to parse offline response: %w (status=%d, body=%s)", err, statusCode, string(body))
	}
	if !result.ok() {
		slog.Error("115 AddOfflineTask error", "cid", cid, "errno", result.errCode(), "error", result.ErrText)
		return fmt.Errorf("offline task error: %s (errno=%d)", result.ErrText, result.errCode())
	}
	slog.Info("115 AddOfflineTask ok", "cid", cid)
	return nil
}
