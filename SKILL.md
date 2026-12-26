---
name: hemelin-mcp-setup
description: Autonomous setup & usage skill for AI agents to install Hemelin MCP from https://github.com/cureerel/hemelin-mcp, authenticate via browser STS callback, upload/handle photos & videos, and collect all required details for listings and tourist spots.
---

# Hemelin MCP Server Setup & Agent Guide

Repository: **https://github.com/cureerel/hemelin-mcp**

---

## 1. Install `hemelin-mcp` Binary

### Option A — Download Prebuilt Binary from GitHub Releases (Recommended)
Pick the binary for your OS and architecture from `https://github.com/cureerel/hemelin-mcp/releases/latest/download/`:
- **macOS Apple Silicon (`darwin-arm64`)**: `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-darwin-arm64`
- **macOS Intel (`darwin-amd64`)**: `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-darwin-amd64`
- **Linux x86_64 (`linux-amd64`)**: `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-linux-amd64`
- **Linux ARM64 (`linux-arm64`)**: `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-linux-arm64`
- **Windows x86_64 (`windows-amd64`)**: `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-windows-amd64.exe`

```bash
curl -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-darwin-arm64" -o hemelin-mcp
chmod +x hemelin-mcp
```

### Option B — Clone & Build From Source (`go 1.24+` + `make`)
```bash
git clone https://github.com/cureerel/hemelin-mcp.git
cd hemelin-mcp
make build
cp -n .env.example .env
```

---

## 2. Configure `.env` & MCP Client

Default `.env`:
```env
HEMELIN_API_URL=http://localhost:4444
WEB_LOGIN_URL=http://localhost:5173/mcp/auth
HEMELIN_STS_KEY=
MCP_TRANSPORT=stdio
MCP_HOST=0.0.0.0
MCP_PORT=8090
```
For production / hosted (`mcp.domain.com`), set `HEMELIN_API_URL=https://hemelinapi.cureerel.com`, `WEB_LOGIN_URL=https://hemelin.cureerel.com/mcp/auth`, and `MCP_TRANSPORT=http`.

Register in `mcpServers`:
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

---

## 3. Authenticate via Browser Callback (Short-Lived STS Key)
1. Authenticated tools **require a logged-in user** — without logging in, protected tools fail.
2. Call `mcp_web_login` — it opens a local `/callback` server and returns `web_login_url` (`<WEB_LOGIN_URL>?callback=http://127.0.0.1:<port>/callback`).
3. Ask the user to open `web_login_url` in their browser, sign in, choose an STS expiry (`1h`, `2h`, `8h`, `24h`), and click **"Authorize & Return to Agent"**.
4. The browser redirects to `/callback?sts_key=...`, automatically activating the agent session.
5. Direct fallback: `mcp_login` with `{ "email": "...", "password": "...", "ttl_hours": 2 }`.
6. Keys expire automatically (default 2h, max 24h) and require re-login.

---

## 4. Photos & Videos (Assets) — How to Ask & Upload
Before creating or updating a listing or tourist spot:
1. **Ask the user** for their photos and/or videos (local file paths, existing storage keys, or URLs) and **which image should be the cover photo** (first item in `images` for listings, or `cover_photo_key` for tourist spots).
2. **Limits & Formats**:
   - Up to **30 photos** per listing or tourist spot.
   - Supported extensions: `.jpg`, `.jpeg`, `.png`, `.webp`, `.mp4`, `.mov`.
3. **Storage Key Upload Flow** (via backend `POST /storage/presign`):
   - Listings use keys like `users/<user_id>/listings/<uuid>.<ext>`.
   - Tourist spots use keys like `spots/<user_id>/<uuid>.<ext>`.
   - Presign returns `{ upload_url, key }`; `PUT` raw bytes to `upload_url`, then pass `key` in `images` / `photos`.
4. Never fabricate or invent photo keys or URLs if the user hasn't provided them.

---

## 5. Required Details to Collect From the User

### Before Calling `create_listing` (Property Listing)
Ask the user for any missing required fields (never guess prices or coordinates):
- **Required**:
  - `name` (listing title)
  - `description` (detailed description)
  - `property_type` (`apartment`, `house`, `room`, `pg`, `studio`, `villa`, `commercial`, `plot`)
  - `rent_amount` (numeric rent)
  - `city`
  - `address_line1` (street address)
  - `latitude` & `longitude` (map coordinates)
- **Recommended to ask**:
  - `rent_period` (`month` or `day`), `deposit`, `available_from` (`YYYY-MM-DD`)
  - `bedrooms`, `bathrooms`, `area_sqft`, `furnishing` (`unfurnished`, `semi_furnished`, `furnished`), `pets_allowed`
  - `preferred_tenants` (`family`, `bachelors`, `company`, `students`), `amenities`
  - `locality`, `region` (state), `postal_code`, `images` (storage keys / URLs)

### Before Calling `create_spot` (Tourist Spot)
- **Required**:
  - `name`, `category` (`Historical monument`, `Nature & waterfall`, `Hill station`, `Religious place`, `Beach`, `Museum`, `Park & garden`, `Adventure spot`, `Lake & river`, `Wildlife sanctuary`, `Viewpoint`, `Cultural destination`)
  - `description`, `city`, `latitude`, `longitude`
- **Recommended to ask**:
  - `tagline`, `state`, `address_line1`, `landmark`, `how_to_reach`, `parking_available`
  - `opening_time`, `closing_time`, `entry_fee_type` (`free`/`paid`), `adult_ticket_price`, `child_ticket_price`, `best_season`, `facilities`, `safety_instructions`
  - `photos` (up to 30) & `cover_photo_key`

---

## 6. Available User Tools (No Admin / Moderator Endpoints)
- **Auth & STS**: `mcp_web_login`, `mcp_login`, `mcp_exchange_sts`, `create_sts_key`, `list_sts_keys`, `revoke_sts_key`
- **Listings**: `search_listings`, `get_listing`, `my_listings`, `create_listing`, `update_listing`, `publish_listing`, `pause_listing`, `delete_listing`
- **Tourist Spots**: `nearby_spots`, `get_spot`, `my_spots`, `create_spot`, `update_spot`, `submit_spot`, `report_spot`
- **Bookings**: `create_booking`, `my_bookings`, `get_booking`, `accept_booking`, `reject_booking`, `complete_booking`, `cancel_booking`
- **Chat & Notifications**: `list_conversations`, `list_messages`, `send_message`, `create_direct_chat`, `list_notifications`, `mark_notification_read`
- **Ratings & Places**: `get_rating_config`, `get_rating_summary`, `list_reviews`, `submit_review`, `places_overview`
