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

## Step 1 — 1-Command Download & Install
Run on macOS or Linux (auto-detects OS & CPU and makes `./hemelin-mcp` executable):
```bash
curl -fsSL https://raw.githubusercontent.com/cureerel/hemelin-mcp/main/install.sh | bash
```
- Windows: download `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-windows-amd64.exe`.

Quick CLI checks (optional before mounting in `mcpServers`):
- `./hemelin-mcp --status` — check if already signed in
- `./hemelin-mcp --login` — print `web_login_url` for the user and wait for browser authorization
- `./hemelin-mcp --set-sts <hm_sts_...>` — save a manual STS key from `/mcp/keys`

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

### Quick Tool Reference (Built-in One-Call Helpers)
| Tool | What it does | Why it helps |
| --- | --- | --- |
| `compose_listing` | Uploads `file_paths[]`/`directory`, auto-geocodes, creates & publishes in one call | Single-call listing creation |
| `batch_upload_media` | Alias for `upload_media` with `file_paths[]`/`directory`; returns keys + public URLs | Eliminates separate URL-building step |
| `preview_listing` | Returns short summary (`name`, `rent`, `images_count`, `geocode`, `status`) | Lets user review draft before publishing |
| `compose_booking` | Accepts `listing_id`, `rent_amount`, `deposit`, `start_date`, optional `special_instructions` | Single-call booking once user confirms |
| `list_bookings_by_range` | Filters bookings overlapping `start_date`..`end_date` | Fast availability check |
| `update_booking_status` | Updates booking status (`accepted`, `rejected`, `completed`, `cancelled`) + optional `reason` | Unified post-creation booking updates |
| `rate_listing` | Submits a `1-5` rating + optional `comment` for a listing | Immediate feedback loop |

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
   - `city`, `address_line1`
   - **Geocoding (Very Important):** `latitude` and `longitude` are required for map & nearby search visibility. `compose_listing` and `create_listing` auto-geocode from `address_line1` + `city` if omitted. If geocoding returns `geocode_failed` or inaccurate coordinates, ask the user for `latitude` and `longitude` and pass them explicitly.
   - Optional: `deposit` (number), `rent_period` (`month`/`day`), `bedrooms`, `bathrooms`, `area_sqft`, `furnishing`, `amenities`, `images`
   - Use `preview_listing` (`id`) to show a short draft summary (`name`, `rent`, `images_count`, `geocode`) before publishing if using `create_listing` + `publish_listing`.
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

## Step 6 — Create & Manage Bookings (Ask → Match → Confirm)
1. **Ask** the user for `listing_id`, `rent_amount`, `deposit`, and `start_date` (`YYYY-MM-DD`).
2. **Match:** Call `get_listing` (or `search_listings` / `my_listings`) and show the matching listing (`name`, `rent_amount`, `address`).
3. **Confirm:** Ask the user to confirm (`yes/no`) before calling `create_booking` or `compose_booking`:
```json
{
  "name": "compose_booking",
  "arguments": {
    "listing_id": "<listing_id>",
    "rent_amount": 15000,
    "deposit": 30000,
    "start_date": "2026-01-10",
    "special_instructions": "Arriving at 2 PM"
  }
}
```
- List my bookings: `{ "name": "my_bookings", "arguments": {} }` (or `list_bookings_by_range` with `start_date`, `end_date`)
- Update status: `update_booking_status` (`id`, `status`: `accepted` | `rejected` | `completed` | `cancelled`, optional `reason`), or `accept_booking` / `reject_booking` / `complete_booking` / `cancel_booking`.

---

## Step 7 — Search (Explicit Empty Results), Tourist Spots, Chat & Reviews
- Search listings: `search_listings` (`q`, `city`, `locality`, `region`, `property_type`, `rent_min`, `rent_max`, `sort`, `limit`, `cursor`) — returns `items: []` when nothing matches.
- Search spots: `search_spots` (`q`, `category`, `lat`, `lng`, `radius_km`), `nearby_spots`, `get_spot` — returns `[]` when nothing matches.
- Create spot: `create_spot` (`name`, `category`, `description`, `city`, `latitude`, `longitude`, `photos`, `cover_photo_key`) → then `submit_spot` (`id`).
- Chat: `list_conversations` → `list_messages` → `send_message`.
- Reviews: `rate_listing` (`listing_id`, `rating`, `comment`) or `get_rating_config` → `submit_review`.
