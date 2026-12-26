---
name: hemelin-mcp-setup
description: Autonomous setup & usage skill for AI agents to download the prebuilt hemelin-mcp binary from https://github.com/cureerel/hemelin-mcp (no cloning, no .env reading), log in via browser callback, upload photos/videos, and manage listings, spots, bookings, and chat.
---

# Hemelin MCP Server Setup & Agent Workflow

Repository: **https://github.com/cureerel/hemelin-mcp**

> **DO NOT `git clone` and DO NOT read/ask for `.env` files.**
> Download the prebuilt binary directly from `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-<os>-<arch>` (`darwin-arm64`, `darwin-amd64`, `linux-amd64`, `linux-arm64`, `windows-amd64.exe`), `chmod +x hemelin-mcp`, run it over `stdio`, and call `mcp_web_login` to authenticate via browser callback.

See [../SKILL.md](../SKILL.md) for the complete tool and workflow guide (`upload_media`, `create_listing`, `update_listing`, `publish_listing`, `create_booking`, `cancel_booking`, `create_spot`, chat, notifications, and reviews).
