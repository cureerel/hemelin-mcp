---
name: hemelin-mcp-setup
description: Autonomous setup skill for AI agents to install (from GitHub Release binary or repo URL), configure, authenticate via browser STS callback, and run the Hemelin MCP server (`hemelin-mcp`).
---

See [../SKILL.md](../SKILL.md) — both files stay identical so agents reading either `SKILL.md` or `skills/SKILL.md` get the complete setup instructions.

Quick install from GitHub Repo URL:
```bash
git clone <REPO_URL> hemelin-mcp-src && cd hemelin-mcp-src && make build && cp -n .env.example .env
```
Or download the release binary from `<REPO_URL>/releases/latest/download/hemelin-mcp-<os>-<arch>` and run `mcp_web_login`.
