# Hemelin MCP Server (`hemelin-mcp`)

Go-based Model Context Protocol (MCP) server for **Hemelin** with **user-scoped STS key authentication** (`hm_sts_...`).
No admin or moderator tools are included.

## Configuration (`.env`)
Copy `.env.example` to `.env`:
```env
HEMELIN_API_URL=http://localhost:4444
HEMELIN_STS_KEY=
MCP_TRANSPORT=stdio
MCP_HOST=0.0.0.0
MCP_PORT=8090
```

## Build Binary
```bash
go build -o hemelin-mcp ./cmd/hemelin-mcp
```

## Modes
1. **Self-hosted local (`stdio`)**:
   - Set `MCP_TRANSPORT=stdio` (default) and run `./hemelin-mcp` from Claude Desktop / Cursor / Antigravity.
2. **Hosted (`mcp.domain.com` over HTTP)**:
   - Set `MCP_TRANSPORT=http` and `MCP_PORT=8090`, then run `./hemelin-mcp`.
   - Clients call `POST https://mcp.domain.com/mcp` passing `Authorization: Bearer <hm_sts_key>` or `X-Hemelin-STS-Key: <hm_sts_key>`.

## Auth & STS Endpoints (Backend)
- `POST /auth/mcp/login` — User login returning `sts_key` + short-lived `access_token`
- `POST /auth/mcp/sts/exchange` — Exchange `sts_key` for a fresh `access_token`
- `POST /auth/mcp/sts-keys` — Create a new STS key (requires JWT)
- `GET /auth/mcp/sts-keys` — List user's STS keys
- `DELETE /auth/mcp/sts-keys/:id` — Revoke an STS key
