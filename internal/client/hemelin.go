package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type HemelinClient struct {
	baseURL string
	http    *http.Client

	mu              sync.RWMutex
	accessToken     string
	accessExpiresAt time.Time
	stsKey          string
}

func New(baseURL, defaultSTSKey string) *HemelinClient {
	return &HemelinClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 30 * time.Second},
		stsKey:  strings.TrimSpace(defaultSTSKey),
	}
}

func (c *HemelinClient) SetSession(stsKey, accessToken string, expiresAt ...time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if stsKey != "" {
		c.stsKey = stsKey
	}
	if accessToken != "" {
		c.accessToken = accessToken
		if len(expiresAt) > 0 && !expiresAt[0].IsZero() {
			c.accessExpiresAt = expiresAt[0]
		} else {
			c.accessExpiresAt = time.Now().UTC().Add(15 * time.Minute)
		}
	}
}

func (c *HemelinClient) ClearSession() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.accessToken = ""
	c.accessExpiresAt = time.Time{}
	c.stsKey = ""
}

func (c *HemelinClient) GetToken() (stsKey, accessToken string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.accessExpiresAt.IsZero() && time.Now().UTC().After(c.accessExpiresAt) {
		return c.stsKey, ""
	}
	return c.stsKey, c.accessToken
}

func (c *HemelinClient) ExchangeSTS(ctx context.Context, stsKey string) (map[string]any, error) {
	body := map[string]any{"sts_key": stsKey}
	raw, err := c.Do(ctx, "POST", "/auth/mcp/sts/exchange", body, "")
	if err != nil {
		return nil, err
	}
	var resp struct {
		Success bool           `json:"success"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(raw, &resp); err == nil && resp.Data != nil {
		if tok, ok := resp.Data["access_token"].(string); ok && tok != "" {
			var exp time.Time
			if expStr, ok := resp.Data["expires_at"].(string); ok {
				exp, _ = time.Parse(time.RFC3339, expStr)
			}
			c.SetSession(stsKey, tok, exp)
		}
		return resp.Data, nil
	}
	return nil, fmt.Errorf("unexpected sts exchange response: %s", string(raw))
}

func (c *HemelinClient) EnsureToken(ctx context.Context, overrideSTS string, requireAuth bool) (string, error) {
	if strings.HasPrefix(overrideSTS, "hm_sts_") {
		data, err := c.ExchangeSTS(ctx, overrideSTS)
		if err != nil {
			c.ClearSession()
			return "", fmt.Errorf("sts_key expired or invalid — user must login again via mcp_login: %w", err)
		}
		tok, _ := data["access_token"].(string)
		return tok, nil
	}
	if overrideSTS != "" {
		return overrideSTS, nil
	}
	sts, tok := c.GetToken()
	if tok != "" {
		return tok, nil
	}
	if sts != "" {
		data, err := c.ExchangeSTS(ctx, sts)
		if err != nil {
			c.ClearSession()
			return "", fmt.Errorf("sts_key expired or invalid — user must login again via mcp_login: %w", err)
		}
		t, _ := data["access_token"].(string)
		return t, nil
	}
	if requireAuth {
		return "", fmt.Errorf("authentication required: user must login first via mcp_login")
	}
	return "", nil
}

func (c *HemelinClient) Do(ctx context.Context, method, path string, body any, bearerToken string) ([]byte, error) {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return raw, fmt.Errorf("api %s %s failed (%d): %s", method, path, resp.StatusCode, string(raw))
	}
	return raw, nil
}

func (c *HemelinClient) UploadFile(ctx context.Context, bearerToken, storagePath, contentType string, data []byte) (string, error) {
	raw, err := c.Do(ctx, "POST", "/storage/presign", map[string]any{
		"path":         storagePath,
		"content_type": contentType,
		"size":         len(data),
	}, bearerToken)
	if err != nil {
		return "", err
	}
	var env struct {
		Data struct {
			UploadURL string `json:"upload_url"`
			URL       string `json:"url"`
			Key       string `json:"key"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", err
	}
	upURL := env.Data.UploadURL
	if upURL == "" {
		upURL = env.Data.URL
	}
	if upURL == "" {
		return "", fmt.Errorf("presign did not return upload_url: %s", string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, upURL, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("storage PUT failed (%d): %s", resp.StatusCode, string(b))
	}
	if env.Data.Key != "" {
		return env.Data.Key, nil
	}
	return storagePath, nil
}

func BuildQuery(params map[string]any) string {
	v := url.Values{}
	for k, val := range params {
		if val == nil {
			continue
		}
		s := strings.TrimSpace(fmt.Sprintf("%v", val))
		if s != "" && s != "<nil>" {
			v.Set(k, s)
		}
	}
	enc := v.Encode()
	if enc == "" {
		return ""
	}
	return "?" + enc
}
