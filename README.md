Unity Codex MCP (Early Preview)
===============================

Unity Codex MCP lets MCP‑aware agents (e.g., Codex) talk to the Unity Editor. The repo contains a Go server, a stdio proxy, and a Unity Editor package. With it you can query the project, run simple editor actions, take screenshots, and generate basic content (e.g., meshes).

Warnings
- 🚧 Experimental, under active development.
- ❗ Do not use in production or main repos.
- 🪟 Windows 10/11 is the primary target; macOS/Linux are secondary.
- 🧪 Tested with a single Unity session; disconnects can happen.

What You Get
- A minimal MCP bridge (stdio + named pipe/TCP) to Unity.
- Unity package that runs operations on the main thread and returns JSON.
- Initial toolset: status, project info, screenshot, list assets, create GameObject, clear console, basic mesh generation.

Requirements
- Windows 10/11 (recommended)
- Unity 6.x Editor
- Go 1.23+ (to build the server/proxy)

Install (Windows)
1) Install Go 1.23+ and ensure it’s on PATH.
2) Build the server and proxy:
   - PowerShell (recommended):
     - Run `setup-server-dev.ps1` to build and start the server with UAC.
   - Manual (alternative):
     - `cd go-server && go build -o unity-codex-mcp.exe`
     - `cd ..\stdio-proxy && go build -o unity-codex-mcp-proxy.exe`
     - Start `go-server\unity-codex-mcp.exe` as Administrator (named pipe may require elevation). If pipe fails, it will fall back to TCP (127.0.0.1:9876). To always enable TCP listener as well, set `UNITY_CODEX_ENABLE_TCP=1` before launching.
3) Install the Unity package:
   - Unity → Package Manager → Add package from disk…
   - Select `unity-package/package.json` in this repo.
   - Window → Codex MCP Bridge. Wait until status is “Connected”.
4) Configure your MCP client:
   - Point it at `stdio-proxy/unity-codex-mcp-proxy.exe`.
   - Example config: `examples/codex_mcp_config.toml`.
   - Auto‑write helper: `installers/install-codex-config.ps1`.

Quick Test
- `unity_status` → connectivity/transport
- `get_project_info` → project path/name/version/active scene
- `take_screenshot` → writes under `Assets/CodexGenerated/Screenshots/`

Commands (MCP Tools)
- `unity_status`
- `get_project_info`
- `take_screenshot` — args: `target?: string`, `focus?: bool`
- `list_assets` — args: `path?: string`, `type?: string`, `search?: string`, `limit?: string|number`
- `create_gameobject` — args: `name: string`, `components?: string (comma‑separated)`, `transform?: string (JSON)`
- `clear_console`
- `execute_unity_command` — args: `command: string`, `args?: object`
- `generate_mesh` — args: `name: string`, `vertices: string (JSON [{x,y,z}...])`, `triangles: string (JSON [int...])`, `collider?: "mesh"|"box"`, `materialPath?: string`

Notes & Limitations
- 🧵 Operations run on Unity’s main thread; long tasks may briefly stall the UI.
- 🔌 On Windows, if named pipe fails with “Access is denied”, the server falls back to TCP (127.0.0.1:9876). Set `UNITY_CODEX_ENABLE_TCP=1` to always start TCP too.
- 🖼️ Scene View must be open for screenshots.
- 🧱 `generate_mesh` assigns a default double‑sided material to avoid pink meshes. Provide `materialPath` to use your own.
- 🔐 Only one Unity connection is supported at a time (the latest replaces the previous).

Auto‑Start / Uninstall (Windows)
- Register a scheduled task at logon with `installers/install-windows.ps1`.
- Uninstall with `installers/install-windows.ps1 -Uninstall`.

Troubleshooting
- “pipe disabled (permission)” → Start the server as Administrator or use TCP fallback.
- “timeout waiting for Unity response” → Is the Unity project open? Is the Codex MCP Bridge window “Connected”? Are command/args valid?
- “pink mesh” → A default double‑sided material is assigned; still pink? Pass a valid `materialPath`.

License & Status
- MIT. Experimental and not production‑ready.
