---
name: hemelin-mcp-setup
description: Autonomous setup & usage skill for AI agents to download the prebuilt hemelin-mcp binary from https://github.com/cureerel/hemelin-mcp (no cloning, no .env reading), log in via browser callback, upload photos/videos, and manage listings, spots, bookings, and chat.
---

# Hemelin MCP Server Setup & Agent Workflow

Repository: **https://github.com/cureerel/hemelin-mcp**

> **IMPORTANT RULES FOR AGENTS**
> - **DO NOT `git clone`** this repository or copy its Go source code.
> - **DO NOT read or ask the user for `.env` files** or manually ask for an STS key.
> - **Download the prebuilt binary** directly from GitHub Releases, register/run it over `stdio`, and call `mcp_web_login` so the user signs in via their browser.

---

## 1. Download & Run the Prebuilt Binary (No Build Required)

Pick the binary matching your OS/arch:
- **macOS Apple Silicon (`darwin-arm64`)**: `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-darwin-arm64`
- **macOS Intel (`darwin-amd64`)**: `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-darwin-amd64`
- **Linux x86_64 (`linux-amd64`)**: `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-linux-amd64`
- **Linux ARM64 (`linux-arm64`)**: `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-linux-arm64`
- **Windows x86_64 (`windows-amd64`)**: `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-windows-amd64.exe`

```bash
curl -fsSL "https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-darwin-arm64" -o ./hemelin-mcp
chmod +x ./hemelin-mcp
```

Register in `mcpServers` (environment variables are optional — defaults point to `http://localhost:4444` and `http://localhost:5173/mcp/auth`, or override with production URLs):
```json
{
  "mcpServers": {
    "hemelin": {
      "command": "./hemelin-mcp",
      "env": {
        "HEMELIN_API_URL": "https://hemelinapi.cureerel.com",
        "WEB_LOGIN_URL": "https://hemelin.cureerel.com/mcp/auth",
        "MCP_TRANSPORT": "stdio"
      }
    }
  }
}
```

---

## 2. Login via Browser Callback (Automatic STS Key)
1. Call `mcp_web_login` (takes no arguments).
   - It starts a local `/callback` listener and returns `web_login_url`.
2. Give `web_login_url` to the user (or open it in the browser).
3. The user logs in on the website, selects the STS key expiry (`1h`, `2h`, `8h`, `24h`), and clicks **"Authorize & Return to Agent"**.
4. The browser redirects to `callback?sts_key=...`, which automatically activates the agent's session.
   - Keys expire automatically (default 2h, max 24h). When expired, call `mcp_web_login` again.

---

## 3. Step-by-Step User Workflows

### A. Upload Photos & Videos (`upload_media`)
Always ask the user which local photos/videos (up to 30) to upload and which photo should be the **cover image**:
```json
{ "name": "upload_media", "arguments": { "file_path": "/path/to/photo.jpg", "scope": "listing" } }
```
- Returns `{ "key": "listings/<id>.jpg", ... }`.
- Use `"scope": "spot"` for tourist spots.

### B. Create & Publish a Property Listing (`create_listing` → `publish_listing`)
Ask the user for any missing required fields (never guess prices or coordinates):
- **Required**: `name`, `description`, `property_type` (`apartment`|`house`|`room`|`pg`|`studio`|`villa`|`commercial`|`plot`), `rent_amount`, `city`, `address_line1`, `latitude`, `longitude`.
- **Recommended**: `images` (put the cover photo key **first**), `rent_period` (`month`|`day`), `deposit`, `available_from` (`YYYY-MM-DD`), `bedrooms`, `bathrooms`, `area_sqft`, `furnishing` (`unfurnished`|`semi_furnished`|`furnished`), `pets_allowed`, `preferred_tenants`, `amenities`, `locality`, `region`, `postal_code`.
- Call `create_listing` → returns `listing_id`, then call `publish_listing` with `{ "id": "<listing_id>" }` to make it live!

### C. Update / Pause / Delete a Listing
- Inspect first with `my_listings` or `get_listing` (`{ "id": "<listing_id>" }`).
- Update fields with `update_listing`:
  ```json
  { "name": "update_listing", "arguments": { "id": "<listing_id>", "patch": { "rent_amount": 15000, "images": ["listings/cover.jpg", "listings/room.jpg"] } } }
  ```
- Pause with `pause_listing`, or delete with `delete_listing`.

### D. Create & Manage Bookings
- **Guest requests booking**: `create_booking` (`listing_id`, `rent_amount`, `deposit`, `start_date`: `YYYY-MM-DD`).
- **View bookings**: `my_bookings` or `get_booking` (`id`).
- **Host responds**: `accept_booking` (`id`) or `reject_booking` (`id`, `reason`).
- **Complete or Cancel**: `complete_booking` (`id`) or `cancel_booking` (`id`).

### E. Tourist Spots
- Upload media with `upload_media` (`scope: "spot"`).
- Call `create_spot` (`name`, `category`, `description`, `city`, `latitude`, `longitude`, `photos`, `cover_photo_key`), then `submit_spot` (`id`) for admin verification.
- Update anytime with `update_spot` (`id`, `patch`), search with `nearby_spots`, or report with `report_spot`.

### F. Chat, Notifications & Reviews
- Chat: `list_conversations`, `list_messages`, `send_message`, `create_direct_chat`.
- Notifications: `list_notifications`, `mark_notification_read`.
- Reviews: `get_rating_config`, `get_rating_summary`, `list_reviews`, `submit_review`.
- Places: `places_overview`.
