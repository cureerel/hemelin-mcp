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

	mu          sync.RWMutex
	accessToken string
	stsKey      string
}

func New(baseURL, defaultSTSKey string) *HemelinClient {
	return &HemelinClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 30 * time.Second},
		stsKey:  strings.TrimSpace(defaultSTSKey),
	}
}

func (c *HemelinClient) SetSession(stsKey, accessToken string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if stsKey != "" {
		c.stsKey = stsKey
	}
	if accessToken != "" {
		c.accessToken = accessToken
	}
}

func (c *HemelinClient) GetToken() (stsKey, accessToken string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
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
			c.SetSession(stsKey, tok)
		}
		return resp.Data, nil
	}
	return nil, fmt.Errorf("unexpected sts exchange response: %s", string(raw))
}

func (c *HemelinClient) EnsureToken(ctx context.Context, overrideSTS string) (string, error) {
	if strings.HasPrefix(overrideSTS, "hm_sts_") {
		data, err := c.ExchangeSTS(ctx, overrideSTS)
		if err != nil {
			return "", err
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
			return "", err
		}
		t, _ := data["access_token"].(string)
		return t, nil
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
