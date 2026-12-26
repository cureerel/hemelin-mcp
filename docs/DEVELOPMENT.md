# Hemelin MCP Server — Developer & Self-Hosting Guide

This document is for developers building or hosting the `hemelin-mcp` server binary.

## Prerequisites
- Go `1.24+`
- `make`

## Build From Source
```bash
make build          # builds ./hemelin-mcp for current OS/arch
make build-all      # cross-compiles darwin/linux/windows binaries into dist/
make test           # runs go test and stdio smoke test
```

## Configuration (`.env`)
Copy `.env.example` to `.env`:
```env
HEMELIN_API_URL=http://localhost:4444
WEB_LOGIN_URL=http://localhost:5173/mcp/auth
HEMELIN_STS_KEY=
MCP_TRANSPORT=stdio
MCP_HOST=0.0.0.0
MCP_PORT=8090
```

## Hosted Mode (`mcp.domain.com`)
Run:
```bash
make run-http
```
Clients send JSON-RPC `POST https://mcp.domain.com/mcp` with header:
- `Authorization: Bearer <hm_sts_key>` or
- `X-Hemelin-STS-Key: <hm_sts_key>`

## Backend Auth & STS Endpoints
- `POST /auth/mcp/login` — User login returning `sts_key` + short-lived `access_token`
- `POST /auth/mcp/sts/exchange` — Exchange `sts_key` for a fresh `access_token`
- `POST /auth/mcp/sts-keys` — Create a new STS key (requires JWT)
- `GET /auth/mcp/sts-keys` — List user's STS keys
- `DELETE /auth/mcp/sts-keys/:id` — Revoke an STS key
