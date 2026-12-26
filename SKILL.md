---
name: hemelin-mcp-setup
description: Step-by-step skill for any AI agent (including small/lightweight models) to download hemelin-mcp, log in via browser callback, upload photos/videos, and run Hemelin user workflows without cloning or reading .env.
---

# Hemelin MCP Agent Skill

Repository: **https://github.com/cureerel/hemelin-mcp**

## Strict Rules (Read First)
1. **NEVER** `git clone` this repository.
2. **NEVER** run `go build`.
3. **NEVER** look for or read `.env` files. (Only ask the user for a manual STS key from `/mcp/keys` if `mcp_web_login` fails or the callback is unreachable.)
4. **ALWAYS** ask the user before guessing any missing price, address, coordinates, or cover photo.

---

## Step 1 — Download the Prebuilt Binary
Run the command for the user's OS (`uname -s` / `uname -m`):
- macOS Apple Silicon (`Darwin` + `arm64`):
  ```bash
  curl -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-darwin-arm64" -o ./hemelin-mcp && chmod +x ./hemelin-mcp
  ```
- macOS Intel (`Darwin` + `x86_64`):
  ```bash
  curl -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-darwin-amd64" -o ./hemelin-mcp && chmod +x ./hemelin-mcp
  ```
- Linux x86_64 (`Linux` + `x86_64`):
  ```bash
  curl -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-linux-amd64" -o ./hemelin-mcp && chmod +x ./hemelin-mcp
  ```
- Linux ARM64 (`Linux` + `aarch64`):
  ```bash
  curl -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-linux-arm64" -o ./hemelin-mcp && chmod +x ./hemelin-mcp
  ```
- Windows:
  Download `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-windows-amd64.exe`.

Register in `mcpServers`:
```json
{
  "mcpServers": {
    "hemelin": {
      "command": "/ABSOLUTE/PATH/TO/hemelin-mcp"
    }
  }
}
```

---

## Step 2 — Log In (Required Before Creating/Updating Anything)
Session auth is persisted to `~/.hemelin/session.json`, so once logged in it survives process restarts.
If any tool returns `{"error":"auth_required","login_url":"..."}`, call `mcp_web_login` (or open the returned `login_url`):
```json
{ "name": "mcp_web_login", "arguments": {} }
```
It reuses a single local callback server per process and returns `web_login_url`. **Do NOT try to open a browser yourself** — send the clickable `web_login_url` to the user:
> "Please open this link in your browser (sign in first if needed), choose an expiry (1h–24h), and click **Authorize & Return to Agent**: `<web_login_url>`"

Once they click **Authorize & Return to Agent**, the browser POSTs the STS key to the local callback and activates your session automatically.

**Fallback if `mcp_web_login` / callback fails:**
If the browser callback is unreachable (or the user is on a headless/remote setup), ask the user to open **`/mcp/keys`** on the Hemelin website (Account → **Manage MCP STS Keys**), generate an STS key (`hm_sts_...`), and paste it to you (or copy the fallback key shown on `/mcp/auth`). Then activate your session by calling:
```json
{ "name": "mcp_exchange_sts", "arguments": { "sts_key": "hm_sts_..." } }
```

---

## Step 3 — Upload Photos / Videos (`upload_media`)
If the user has local image/video files (up to 30), ask which file is the **cover photo**, then upload them in a single call using `file_paths` or `directory` (or `file_path` for one file):
```json
{
  "name": "upload_media",
  "arguments": {
    "file_paths": ["/abs/path/cover.jpg", "/abs/path/room.jpg"],
    "scope": "listing"
  }
}
```
Response returns each uploaded item with `{ "key": "listings/abc123.jpg", "url": "https://..." }`. Collect all `key` values with the cover photo **first**.
*(For tourist spots, set `"scope": "spot"`. You can also pass `"directory": "/abs/path/assets"` instead of `file_paths`.)*

---

## Step 4 — Create & Publish a Listing (`compose_listing` or `create_listing`)
**Fastest way — `compose_listing`** (uploads `file_paths` or `directory`, auto-geocodes `address_line1` + `city` if `latitude`/`longitude` are omitted, creates, and publishes in one call):
```json
{
  "name": "compose_listing",
  "arguments": {
    "name": "Sunny 2BHK Apartment",
    "description": "Spacious 2BHK near main road with parking.",
    "property_type": "apartment",
    "rent_amount": 15000,
    "city": "Patna",
    "address_line1": "Boring Road",
    "file_paths": ["/abs/path/cover.jpg", "/abs/path/room.jpg"]
  }
}
```
1. Always ask the user for any missing required details before calling:
   - `name` (title)
   - `description`
   - `property_type` (`apartment`, `house`, `room`, `pg`, `studio`, `villa`, `commercial`, `plot`)
   - `rent_amount` (number)
   - `city`, `address_line1` (`latitude` & `longitude` are optional — auto-geocoded from address if omitted)
   - Optional: `deposit` (number), `rent_period` (`month`/`day`), `bedrooms`, `bathrooms`, `area_sqft`, `furnishing`, `amenities`, `images`
2. Or call `create_listing` directly with pre-uploaded `images` keys, then call `publish_listing` with the returned `listing_id`:
```json
{
  "name": "create_listing",
  "arguments": {
    "name": "Sunny 2BHK Apartment",
    "description": "Spacious 2BHK near main road with parking.",
    "property_type": "apartment",
    "rent_amount": 15000,
    "city": "Patna",
    "address_line1": "Boring Road",
    "images": ["listings/cover.jpg", "listings/room.jpg"]
  }
}
```
3. Call `publish_listing` with the returned `listing_id`:
```json
{ "name": "publish_listing", "arguments": { "id": "<listing_id>" } }
```

---

## Step 5 — Update, Pause, or Delete a Listing
```json
{
  "name": "update_listing",
  "arguments": {
    "id": "<listing_id>",
    "patch": { "rent_amount": 14000, "description": "Updated description" }
  }
}
```
- Pause: `{ "name": "pause_listing", "arguments": { "id": "<listing_id>" } }`
- Delete: `{ "name": "delete_listing", "arguments": { "id": "<listing_id>" } }`

---

## Step 6 — Create & Manage Bookings
- Request a booking (IDs are strings, money values are numbers):
```json
{
  "name": "create_booking",
  "arguments": {
    "listing_id": "<listing_id>",
    "rent_amount": 15000,
    "deposit": 30000,
    "start_date": "2026-01-10"
  }
}
```
- List my bookings: `{ "name": "my_bookings", "arguments": {} }`
- Host accept: `{ "name": "accept_booking", "arguments": { "id": "12" } }`
- Host reject: `{ "name": "reject_booking", "arguments": { "id": "12", "reason": "Not available" } }`
- Complete: `{ "name": "complete_booking", "arguments": { "id": "12" } }`
- Cancel: `{ "name": "cancel_booking", "arguments": { "id": "12" } }`

---

## Step 7 — Search, Tourist Spots, Chat & Reviews
- Search listings: `search_listings` (`q`, `city`, `locality`, `region`, `property_type`, `rent_min`, `rent_max`, `sort`, `limit`, `cursor`)
- Search spots: `search_spots` (`q`, `category`, `lat`, `lng`, `radius_km`), `nearby_spots`, `get_spot`
- Create spot: `create_spot` (`name`, `category`, `description`, `city`, `latitude`, `longitude`, `photos`, `cover_photo_key`) → then `submit_spot` (`id`).
- Chat: `list_conversations` → `list_messages` → `send_message`.
- Reviews: `get_rating_config` → `submit_review`.
