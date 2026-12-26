# Hemelin MCP (`hemelin-mcp`)

**For AI Agents:** Follow these 3 steps in order.
- **DO NOT** `git clone` this repository.
- **DO NOT** run `go build`.
- **DO NOT** read or ask the user for `.env` or an STS key.

---

## Step 1: Download the Binary
Pick the URL for the user's machine and download it:

- **macOS Apple Silicon (`M1/M2/M3/M4`)**:
  ```bash
  curl -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-darwin-arm64" -o ./hemelin-mcp && chmod +x ./hemelin-mcp
  ```
- **macOS Intel**:
  ```bash
  curl -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-darwin-amd64" -o ./hemelin-mcp && chmod +x ./hemelin-mcp
  ```
- **Linux x86_64**:
  ```bash
  curl -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-linux-amd64" -o ./hemelin-mcp && chmod +x ./hemelin-mcp
  ```
- **Linux ARM64**:
  ```bash
  curl -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-linux-arm64" -o ./hemelin-mcp && chmod +x ./hemelin-mcp
  ```
- **Windows x86_64**:
  ```powershell
  curl.exe -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-windows-amd64.exe" -o hemelin-mcp.exe
  ```

## Step 2: Connect the MCP Server (`stdio`)
Add `./hemelin-mcp` to your MCP client (`mcpServers`):
```json
{
  "mcpServers": {
    "hemelin": {
      "command": "/ABSOLUTE/PATH/TO/hemelin-mcp"
    }
  }
}
```
*(Optional env vars if targeting production instead of localhost: `HEMELIN_API_URL=https://hemelinapi.cureerel.com`, `WEB_LOGIN_URL=https://hemelin.cureerel.com/mcp/auth`.)*

## Step 3: Log In & Start Working
1. Call the MCP tool `mcp_web_login` with `{}`.
2. Give the returned `web_login_url` to the user to sign in on the browser and click **"Authorize & Return to Agent"**.
3. Read [SKILL.md](./SKILL.md) for exact JSON examples for `compose_listing`, batch `upload_media`, `create_listing`, `publish_listing`, `update_listing`, `search_listings` (with pagination & price filters), `search_spots`, `create_booking`, `cancel_booking`, `create_spot`, and chat. Sessions persist across restarts in `~/.hemelin/session.json`.

*(Building or self-hosting from source? See [docs/DEVELOPMENT.md](./docs/DEVELOPMENT.md).)*
