# Hemelin MCP Server (`hemelin-mcp`)

Prebuilt Go MCP server for **Hemelin** with **browser STS callback login** (`mcp_web_login`), **media upload** (`upload_media`), and **user-scoped tools** (listings, tourist spots, bookings, chat, notifications, ratings, places). Zero admin or moderator tools are included.

## For AI Agents
Read [SKILL.md](./SKILL.md) (or `skills/SKILL.md`).
- **Do not clone or build from source** — download the prebuilt binary directly from:
  `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-<os>-<arch>`
- **Do not read or ask for `.env` files** — call `mcp_web_login` to open the browser login & STS expiry selector (`WEB_LOGIN_URL`), which automatically calls back with an STS key.

## Release Binaries
- `hemelin-mcp-darwin-arm64`
- `hemelin-mcp-darwin-amd64`
- `hemelin-mcp-linux-amd64`
- `hemelin-mcp-linux-arm64`
- `hemelin-mcp-windows-amd64.exe`

## Hosted Mode (`mcp.domain.com`)
Run `./hemelin-mcp` with `MCP_TRANSPORT=http` and `MCP_PORT=8090`. Clients send JSON-RPC `POST /mcp` with `Authorization: Bearer <hm_sts_key>` or `X-Hemelin-STS-Key: <hm_sts_key>`.
