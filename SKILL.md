---
name: hemelin-mcp-setup
description: Self-contained skill for AI agents to build, configure, authenticate (via STS keys), and operate the Hemelin MCP server binary (`hemelin-mcp`) in local (`stdio`) or hosted (`http`) mode.
---

# Hemelin MCP Server Setup Skill

Follow these steps to set up and connect to the **Hemelin MCP Server** (`hemelin-mcp`) autonomously.

## 1. Prerequisites & Build
Ensure Go (`1.24+`) is installed. From the `mcp` directory:
```bash
go build -o hemelin-mcp ./cmd/hemelin-mcp
```

## 2. Configure `.env`
Copy `.env.example` to `.env` if `.env` does not exist:
```bash
cp -n .env.example .env
```
Edit `.env`:
- **Self-hosted local (`stdio`)**:
  ```env
  HEMELIN_API_URL=http://localhost:4444
  HEMELIN_STS_KEY=
  MCP_TRANSPORT=stdio
  ```
- **Platform-hosted (`https://mcp.domain.com`)**:
  ```env
  HEMELIN_API_URL=https://hemelinapi.cureerel.com
  HEMELIN_STS_KEY=
  MCP_TRANSPORT=http
  MCP_HOST=0.0.0.0
  MCP_PORT=8090
  ```

## 3. Register in Your Agent / IDE MCP Config

### Local `stdio` Binary
Add to your MCP client config (Claude Desktop, Cursor, Antigravity, etc.):
```json
{
  "mcpServers": {
    "hemelin": {
      "command": "/Users/cure/Developer/Hemelin/mcp/hemelin-mcp",
      "env": {
        "HEMELIN_API_URL": "http://localhost:4444",
        "HEMELIN_STS_KEY": "<optional_hm_sts_key>",
        "MCP_TRANSPORT": "stdio"
      }
    }
  }
}
```

### Hosted HTTP Endpoint (`mcp.domain.com`)
Run `./hemelin-mcp` with `MCP_TRANSPORT=http`. Clients send JSON-RPC `POST` requests to `https://mcp.domain.com/mcp` with header:
```http
Authorization: Bearer <hm_sts_key>
```
(or `X-Hemelin-STS-Key: <hm_sts_key>`).

## 4. Authenticate & Manage STS Keys
1. Authenticated tools **require a valid user login** — without logging in, protected calls will fail.
2. **Browser Login (Recommended)**: Call `mcp_web_login` to get `WEB_LOGIN_URL` (default `http://localhost:5173/mcp/auth`), open it in a browser so the user logs in and generates an `hm_sts_...` key, then call `mcp_exchange_sts` with `{ "sts_key": "hm_sts_..." }`.
3. **Direct Login**: Or call `mcp_login` with `{ "email": "...", "password": "...", "agent_name": "My Agent", "ttl_hours": 2 }` (default 2h, max 24h).
4. Once the STS key expires, the session is cleared and the user must log in again.
5. Manage keys anytime with:
   - `create_sts_key` (`POST /auth/mcp/sts-keys`)
   - `list_sts_keys` (`GET /auth/mcp/sts-keys`)
   - `revoke_sts_key` (`DELETE /auth/mcp/sts-keys/:id`)

## 5. Available User Tools
All tools are strictly user-scoped (no admin or moderator endpoints):
- **Listings**: `search_listings`, `get_listing`, `my_listings`, `create_listing`, `update_listing`, `publish_listing`, `pause_listing`, `delete_listing`
- **Tourist Spots**: `nearby_spots`, `get_spot`, `my_spots`, `create_spot`, `update_spot`, `submit_spot`, `report_spot`
- **Bookings**: `create_booking`, `my_bookings`, `get_booking`, `accept_booking`, `reject_booking`, `complete_booking`, `cancel_booking`
- **Chat & Notifications**: `list_conversations`, `list_messages`, `send_message`, `create_direct_chat`, `list_notifications`, `mark_notification_read`
- **Ratings & Places**: `get_rating_config`, `get_rating_summary`, `list_reviews`, `submit_review`, `places_overview`

## 6. Smoke Test
Verify the binary responds to MCP `initialize` and `tools/list`:
```bash
printf '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}\n{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}\n' | ./hemelin-mcp
```
