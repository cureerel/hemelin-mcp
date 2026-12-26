---
name: hemelin-mcp-setup
description: Step-by-step skill for any AI agent (including small/lightweight models) to download hemelin-mcp, log in via browser callback, upload photos/videos, and run Hemelin user workflows without cloning or reading .env.
---

# Hemelin MCP Agent Skill

Repository: **https://github.com/cureerel/hemelin-mcp**

## Strict Rules (Read First)
1. **NEVER** `git clone` this repository.
2. **NEVER** run `go build`.
3. **NEVER** look for, read, or ask the user for `.env` or a manual STS key.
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
Call `mcp_web_login` with empty arguments:
```json
{ "name": "mcp_web_login", "arguments": {} }
```
It returns `web_login_url`. Tell the user:
> "Please open this link in your browser, log in, choose an expiry (1h–24h), and click **Authorize & Return to Agent**: `<web_login_url>`"

Once they click **Authorize & Return to Agent**, the browser redirects to the local callback and activates your session automatically.

---

## Step 3 — Upload Photos / Videos (`upload_media`)
If the user has local image/video files (up to 30), ask which file is the **cover photo**, then upload each file one by one:
```json
{
  "name": "upload_media",
  "arguments": {
    "file_path": "/absolute/path/to/photo1.jpg",
    "scope": "listing"
  }
}
```
Response gives `{ "key": "listings/abc123.jpg" }`. Collect all returned `key` values into a list with the cover photo **first**.
*(For tourist spots, set `"scope": "spot"`.)*

---

## Step 4 — Create & Publish a Listing
1. Ask the user for any missing required details:
   - `name` (title)
   - `description`
   - `property_type` (`apartment`, `house`, `room`, `pg`, `studio`, `villa`, `commercial`, `plot`)
   - `rent_amount` (number)
   - `city`, `address_line1`, `latitude`, `longitude`
   - Optional: `deposit`, `rent_period` (`month`/`day`), `bedrooms`, `bathrooms`, `area_sqft`, `furnishing`, `amenities`, `images`
2. Call `create_listing`:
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
    "latitude": 25.612,
    "longitude": 85.115,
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
- Request a booking:
```json
{
  "name": "create_booking",
  "arguments": {
    "listing_id": "<listing_id>",
    "rent_amount": "15000",
    "deposit": "30000",
    "start_date": "2026-01-10"
  }
}
```
- List my bookings: `{ "name": "my_bookings", "arguments": {} }`
- Host accept: `{ "name": "accept_booking", "arguments": { "id": 12 } }`
- Host reject: `{ "name": "reject_booking", "arguments": { "id": 12, "reason": "Not available" } }`
- Complete: `{ "name": "complete_booking", "arguments": { "id": 12 } }`
- Cancel: `{ "name": "cancel_booking", "arguments": { "id": 12 } }`

---

## Step 7 — Tourist Spots, Chat & Reviews
- Create spot: `create_spot` (`name`, `category`, `description`, `city`, `latitude`, `longitude`, `photos`, `cover_photo_key`) → then `submit_spot` (`id`).
- Chat: `list_conversations` → `list_messages` → `send_message`.
- Reviews: `get_rating_config` → `submit_review`.
