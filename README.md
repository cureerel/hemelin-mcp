# Hemelin MCP (`hemelin-mcp`)

**For AI Agents:** Follow these 3 steps in order.
- **DO NOT** `git clone` this repository.
- **DO NOT** run `go build`.
- **DO NOT** read or ask the user for `.env` or an STS key.

---

## Step 1: One-Command Download & Install
Run on macOS / Linux (auto-detects OS & CPU architecture and sets `+x`):
```bash
curl -fsSL https://raw.githubusercontent.com/cureerel/hemelin-mcp/main/install.sh | bash
```
*(Windows x86_64: `curl.exe -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-windows-amd64.exe" -o hemelin-mcp.exe`)*

## Step 2: Log In (< 30 seconds)
Choose **either**:
- **Browser link (`--login` or `mcp_web_login`):** Run `./hemelin-mcp --login` (or call `mcp_web_login` once mounted) and give the printed `web_login_url` link to the user. Once they sign in and click **Authorize & Return to Agent**, your session is saved to `~/.hemelin/session.json`.
- **Manual STS key (`--set-sts`):** If the user already created an STS key at `/mcp/keys`, run `./hemelin-mcp --set-sts <hm_sts_...>`.

## Step 3: Connect the MCP Server (`stdio`)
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

Read [SKILL.md](./SKILL.md) for exact JSON examples for `compose_listing` (auto-geocodes `address_line1` + `city`, or pass `latitude`/`longitude` directly — geocoding is required for map/nearby search), `preview_listing`, `batch_upload_media`, `search_listings`, `search_spots`, `compose_booking` / `create_booking` (ask → match → confirm), `list_bookings_by_range`, `update_booking_status`, `rate_listing`, `create_spot`, and chat. Sessions persist across restarts in `~/.hemelin/session.json`.

*(Building or self-hosting from source? See [docs/DEVELOPMENT.md](./docs/DEVELOPMENT.md).)*
