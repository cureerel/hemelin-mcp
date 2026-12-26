---
name: hemelin-mcp-setup
description: Autonomous setup skill for AI agents to install (from GitHub Release binary or repo URL), configure, authenticate via browser STS callback, and run the Hemelin MCP server (`hemelin-mcp`).
---

# Hemelin MCP Server Setup Skill

When the user provides this repository URL, follow these steps to install and start using **Hemelin MCP** autonomously.

## 1. Install `hemelin-mcp` Binary (Choose Fastest Option)

### Option A — Download Prebuilt Binary from GitHub Releases (No Go required)
Detect OS (`darwin` / `linux` / `windows`) and ARCH (`arm64` / `amd64`), then download from `<REPO_URL>/releases/latest/download/`:
```bash
# Example for macOS Apple Silicon (darwin-arm64):
curl -fsSL "<REPO_URL>/releases/latest/download/hemelin-mcp-darwin-arm64" -o hemelin-mcp
chmod +x hemelin-mcp
```
Available release assets:
- `hemelin-mcp-darwin-arm64`
- `hemelin-mcp-darwin-amd64`
- `hemelin-mcp-linux-amd64`
- `hemelin-mcp-linux-arm64`
- `hemelin-mcp-windows-amd64.exe`

### Option B — Build From Source (`go 1.24+` + `make`)
```bash
git clone <REPO_URL> hemelin-mcp-src
cd hemelin-mcp-src
make build
```

## 2. Configure `.env`
```bash
cp -n .env.example .env
```
Default values:
- **Local (`stdio`)**:
  ```env
  HEMELIN_API_URL=http://localhost:4444
  WEB_LOGIN_URL=http://localhost:5173/mcp/auth
  MCP_TRANSPORT=stdio
  ```
- **Hosted (`https://mcp.domain.com`)**:
  ```env
  HEMELIN_API_URL=https://hemelinapi.cureerel.com
  WEB_LOGIN_URL=https://hemelin.cureerel.com/mcp/auth
  MCP_TRANSPORT=http
  MCP_HOST=0.0.0.0
  MCP_PORT=8090
  ```

## 3. Register in Your Agent / IDE MCP Config

### Local `stdio`
```json
{
  "mcpServers": {
    "hemelin": {
      "command": "/absolute/path/to/hemelin-mcp",
      "env": {
        "HEMELIN_API_URL": "http://localhost:4444",
        "WEB_LOGIN_URL": "http://localhost:5173/mcp/auth",
        "MCP_TRANSPORT": "stdio"
      }
    }
  }
}
```

### Hosted HTTP (`mcp.domain.com`)
Run `make run-http`. Clients call `POST https://mcp.domain.com/mcp` with `Authorization: Bearer <hm_sts_key>` (or `X-Hemelin-STS-Key: <hm_sts_key>`).

## 4. Authenticate via Browser Callback (Short-Lived STS Key)
1. Authenticated tools **require a logged-in Hemelin user** — without logging in, protected calls fail.
2. Call tool `mcp_web_login`. It starts a local `/callback` server and returns `web_login_url` (`<WEB_LOGIN_URL>?callback=http://127.0.0.1:<port>/callback`).
3. Open `web_login_url` in the browser. Once the user signs in, chooses an expiry (`1h`, `2h`, `8h`, `24h`), and clicks **"Authorize & Return to Agent"**, the browser redirects back to `/callback?sts_key=...`, which automatically activates the session.
4. Direct fallback: call `mcp_login` with `{ "email": "...", "password": "...", "ttl_hours": 2 }`.
5. Once the STS key expires (default 2h, max 24h), the session clears and the user must log in again.

## 5. Available User Tools (No Admin / Moderator Endpoints)
- **Auth & STS**: `mcp_web_login`, `mcp_login`, `mcp_exchange_sts`, `create_sts_key`, `list_sts_keys`, `revoke_sts_key`
- **Listings**: `search_listings`, `get_listing`, `my_listings`, `create_listing`, `update_listing`, `publish_listing`, `pause_listing`, `delete_listing`
- **Tourist Spots**: `nearby_spots`, `get_spot`, `my_spots`, `create_spot`, `update_spot`, `submit_spot`, `report_spot`
- **Bookings**: `create_booking`, `my_bookings`, `get_booking`, `accept_booking`, `reject_booking`, `complete_booking`, `cancel_booking`
- **Chat & Notifications**: `list_conversations`, `list_messages`, `send_message`, `create_direct_chat`, `list_notifications`, `mark_notification_read`
- **Ratings & Places**: `get_rating_config`, `get_rating_summary`, `list_reviews`, `submit_review`, `places_overview`

## 6. Smoke Test
```bash
make test
```
