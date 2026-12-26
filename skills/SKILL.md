---
name: hemelin-mcp-setup
description: Autonomous setup & usage skill for AI agents to install Hemelin MCP from https://github.com/cureerel/hemelin-mcp, authenticate via browser STS callback, upload/handle photos & videos, and collect all required details for listings and tourist spots.
---

# Hemelin MCP Server Setup & Agent Guide

Repository: **https://github.com/cureerel/hemelin-mcp**

See [../SKILL.md](../SKILL.md) for the full guide. Quick install from GitHub:
```bash
git clone https://github.com/cureerel/hemelin-mcp.git && cd hemelin-mcp && make build && cp -n .env.example .env
```
Or download the release binary from `https://github.com/cureerel/hemelin-mcp/releases/latest/download/hemelin-mcp-<os>-<arch>` (`darwin-arm64`, `darwin-amd64`, `linux-amd64`, `linux-arm64`, `windows-amd64.exe`).
