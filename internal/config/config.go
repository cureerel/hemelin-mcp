package config

import (
	"bufio"
	"os"
	"strings"
)

type Config struct {
	APIURL      string
	WebLoginURL string
	DefaultSTS  string
	Transport   string // "stdio" | "http"
	Host        string
	Port        string
}

func Load() Config {
	loadDotEnv(".env")
	return Config{
		APIURL:      strings.TrimRight(getEnv("HEMELIN_API_URL", "http://localhost:4444"), "/"),
		WebLoginURL: strings.TrimSpace(getEnv("WEB_LOGIN_URL", "http://localhost:5173/mcp/auth")),
		DefaultSTS:  strings.TrimSpace(os.Getenv("HEMELIN_STS_KEY")),
		Transport:   strings.ToLower(getEnv("MCP_TRANSPORT", "stdio")),
		Host:        getEnv("MCP_HOST", "0.0.0.0"),
		Port:        getEnv("MCP_PORT", "8090"),
	}
}

func getEnv(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
	_ = sc.Err()
}
