package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type persistedSession struct {
	STSKey          string    `json:"sts_key"`
	AccessToken     string    `json:"access_token"`
	AccessExpiresAt time.Time `json:"access_expires_at"`
}

type HemelinClient struct {
	baseURL     string
	http        *http.Client
	sessionPath string

	mu              sync.RWMutex
	accessToken     string
	accessExpiresAt time.Time
	stsKey          string
}

func defaultSessionPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".hemelin", "session.json")
}

func New(baseURL, defaultSTSKey string) *HemelinClient {
	c := &HemelinClient{
		baseURL:     strings.TrimRight(baseURL, "/"),
		http:        &http.Client{Timeout: 30 * time.Second},
		sessionPath: defaultSessionPath(),
		stsKey:      strings.TrimSpace(defaultSTSKey),
	}
	c.loadPersisted()
	return c
}

func (c *HemelinClient) loadPersisted() {
	if c.sessionPath == "" {
		return
	}
	b, err := os.ReadFile(c.sessionPath)
	if err != nil {
		return
	}
	var s persistedSession
	if json.Unmarshal(b, &s) != nil {
		return
	}
	if c.stsKey == "" && s.STSKey != "" {
		c.stsKey = s.STSKey
	}
	if s.AccessToken != "" && time.Now().UTC().Before(s.AccessExpiresAt) {
		c.accessToken = s.AccessToken
		c.accessExpiresAt = s.AccessExpiresAt
	}
}

func (c *HemelinClient) savePersisted() {
	if c.sessionPath == "" {
		return
	}
	c.mu.RLock()
	s := persistedSession{
		STSKey:          c.stsKey,
		AccessToken:     c.accessToken,
		AccessExpiresAt: c.accessExpiresAt,
	}
	c.mu.RUnlock()
	_ = os.MkdirAll(filepath.Dir(c.sessionPath), 0o700)
	if b, err := json.MarshalIndent(s, "", "  "); err == nil {
		_ = os.WriteFile(c.sessionPath, b, 0o600)
	}
}

func (c *HemelinClient) SetSession(stsKey, accessToken string, expiresAt ...time.Time) {
	c.mu.Lock()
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
	c.mu.Unlock()
	c.savePersisted()
}

func (c *HemelinClient) ClearSession() {
	c.mu.Lock()
	c.accessToken = ""
	c.accessExpiresAt = time.Time{}
	c.stsKey = ""
	c.mu.Unlock()
	if c.sessionPath != "" {
		_ = os.Remove(c.sessionPath)
	}
}

func (c *HemelinClient) SessionInfo() (hasSTS bool, accessExpiresAt time.Time) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.stsKey != "", c.accessExpiresAt
}

func UserIDFromJWT(tok string) string {
	parts := strings.Split(tok, ".")
	if len(parts) < 2 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims map[string]any
	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	for _, k := range []string{"user_id", "sub", "id"} {
		if v, ok := claims[k]; ok && v != nil {
			return fmt.Sprintf("%v", v)
		}
	}
	return ""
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
			return "", fmt.Errorf("sts_key expired or invalid: %w", err)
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
			return "", fmt.Errorf("sts_key expired or invalid: %w", err)
		}
		t, _ := data["access_token"].(string)
		return t, nil
	}
	if requireAuth {
		return "", fmt.Errorf("auth_required")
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

func (c *HemelinClient) ResolveObjectURL(ctx context.Context, key, bearerToken string) string {
	if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
		return key
	}
	if su := strings.TrimRight(os.Getenv("STORAGE_URL"), "/"); su != "" {
		return su + "/" + strings.TrimLeft(key, "/")
	}
	raw, err := c.Do(ctx, "GET", "/storage/object?key="+url.QueryEscape(key), nil, bearerToken)
	if err == nil {
		var env struct {
			URL  string `json:"url"`
			Data struct {
				URL string `json:"url"`
			} `json:"data"`
		}
		if json.Unmarshal(raw, &env) == nil {
			if env.Data.URL != "" {
				return env.Data.URL
			}
			if env.URL != "" {
				return env.URL
			}
		}
	}
	return c.baseURL + "/storage/object?key=" + url.QueryEscape(key)
}

func (c *HemelinClient) UploadFile(ctx context.Context, bearerToken, storagePath, contentType string, data []byte) (string, string, error) {
	raw, err := c.Do(ctx, "POST", "/storage/presign", map[string]any{
		"path":         storagePath,
		"content_type": contentType,
		"size":         len(data),
	}, bearerToken)
	if err != nil {
		return "", "", err
	}
	var env struct {
		Data struct {
			UploadURL string `json:"upload_url"`
			URL       string `json:"url"`
			Key       string `json:"key"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", "", err
	}
	upURL := env.Data.UploadURL
	if upURL == "" {
		upURL = env.Data.URL
	}
	if upURL == "" {
		return "", "", fmt.Errorf("presign did not return upload_url: %s", string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, upURL, bytes.NewReader(data))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		return "", "", fmt.Errorf("storage PUT failed (%d): %s", resp.StatusCode, string(b))
	}
	finalKey := storagePath
	if env.Data.Key != "" {
		finalKey = env.Data.Key
	}
	publicURL := c.ResolveObjectURL(ctx, finalKey, bearerToken)
	return finalKey, publicURL, nil
}

func GeocodeAddress(ctx context.Context, address, city string) (float64, float64, error) {
	q := strings.TrimSpace(strings.Trim(address+", "+city, ", "))
	if q == "" {
		return 0, 0, fmt.Errorf("empty address")
	}
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	u := "https://nominatim.openstreetmap.org/search?format=json&limit=1&q=" + url.QueryEscape(q)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("User-Agent", "hemelin-mcp/1.0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	var rows []struct {
		Lat string `json:"lat"`
		Lon string `json:"lon"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil || len(rows) == 0 {
		return 0, 0, fmt.Errorf("address not found")
	}
	lat, err1 := strconv.ParseFloat(rows[0].Lat, 64)
	lng, err2 := strconv.ParseFloat(rows[0].Lon, 64)
	if err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("invalid coordinates")
	}
	return lat, lng, nil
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
