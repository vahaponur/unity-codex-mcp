Unity Codex MCP
================

Unity Codex MCP bridges MCP-aware agents (such as Codex) with the Unity Editor. The repository ships an always-on Go server, a stdio proxy, and a Unity Editor package so automate-able workflows can inspect projects, trigger editor actions, and capture context.

Highlights
---------
- Go-based MCP server that communicates with agents over stdio and forwards requests to Unity via named pipes (Windows) or TCP fallback.
- Unity Editor package that handles the transport, queues work on the main thread, and returns structured JSON responses.
- Basic tool surface today: connection status, project metadata, screenshot capture, and generic Unity command execution.

Repository Layout
-----------------
- `go-server/` – MCP stdio server exposing Unity transport listeners and tool handlers.
- `stdio-proxy/` – lightweight MCP server that forwards stdio traffic to the always-on service (localhost:8765).
- `unity-package/` – Editor-only Unity package that connects to the bridge and routes commands to handlers.
- `docs/` – Additional background, roadmap, and design notes.

Prerequisites
-------------
- Windows 10/11 recommended. Unity 6.x Editor for the package.
- Go 1.23 or newer to build the binaries.

Quick Start
-----------
1. Build the binaries:
   ```bash
   cd go-server && go build -o unity-codex-mcp.exe
   cd ../stdio-proxy && go build -o unity-codex-mcp-proxy.exe
   ```
   The optional `app.rc` manifest can be embedded with `windres` if you need elevated pipe permissions.
2. Launch the Go server (`unity-codex-mcp.exe`) on the Windows host. It listens on stdio, the named pipe `\\.\pipe\UnityCodexMCP`, and falls back to TCP `127.0.0.1:9876` if the pipe is unavailable.
3. Install the Unity package via Package Manager → “Add package from disk…” and select `unity-package/package.json`. The Codex MCP Bridge window (Window → Codex MCP Bridge) shows connection state and recent messages.
4. Point your MCP client to `stdio-proxy/unity-codex-mcp-proxy.exe` (see `examples/codex_mcp_config.toml` or the PowerShell helper script in `installers/`).

Available Tools
---------------
- `unity_status` – Reports bridge connectivity and transport.
- `get_project_info` – Returns path, project name, Unity version, and active scene.
- `take_screenshot` – Captures the Scene view, optionally focusing on a named GameObject.
- `execute_unity_command` – Forwards arbitrary Unity commands (e.g., `save_scene`).

Additional Resources
--------------------
- Long-form design goals and future work live in `docs/project-plan.md`.
- Installer scripts (`installers/`) help register the Windows service or write Codex CLI configuration.

Contributions & Roadmap
-----------------------
The current MVP focuses on connectivity and a handful of editor operations. Planned enhancements include richer asset tooling, mesh/shader generation, diagnostics UI, and stricter schema validation. Contributions and issue reports are welcome.
