# Unity Codex MCP – Technical Blueprint (v2)

## 1. Vision

Create a Windows-first Model Context Protocol (MCP) bridge that pairs Codex (GPT‑5) running from WSL with the Unity Editor on Windows, so Codex can author content directly in-engine. The bridge must:

- Maintain all current Unity MCP capabilities (GameObject management, asset queries, screenshots, shader generation, mesh generation, etc.)
- Provide robust data contracts so Codex can stream high-fidelity metadata both ways
- Focus on deterministic behavior when Codex converts natural-language prompts into shader source code or mesh vertex data

Codex is the recommended client; other agents may connect but may not achieve the same quality. Even though Codex desktop binaries are not available on Windows, the server must support STDIO clients that originate inside WSL (mirroring the current setup where WSL can talk to Unity through the host).

## 2. Goals & Requirements

### Platform Priorities

1. **Windows 11/10:** First-class, thoroughly tested, MSI/batch installer. Unity editor runs on Windows, Codex client runs inside WSL; transport must respect that split.
2. **macOS & Linux:** Nice-to-have; Go server must compile and run, but QA can focus on Windows.

### Functional Requirements

- Full parity with legacy tools:
  - `unity_status`, `execute_unity_command`, `list_assets`, `create_gameobject`, `clear_console`, `generate_shader`, `generate_mesh`, `take_screenshot`, `get_project_info`
- Mesh & shader generators must accept structured JSON and emit structured results (no `ToString()` fallbacks)
- Screenshot tooling shall return resolved absolute paths and metadata ready for Codex reasoning
- Automatic focus, reconnection, and scene awareness

### Non-Functional Requirements

- Stable Go server with clean start/stop semantics; priority is preventing transport drops or wedging when Codex is on WSL and Unity is on Windows
- Unity side must remain responsive by keeping operations main-thread safe, but guard rails mainly ensure the server/session doesn't disconnect unexpectedly
- Avoid brittle manual JSON parsing; use an actual serializer

## 3. High-Level Architecture

md```
Codex MCP Client (stdio, running in WSL)
|
v
Go MCP Server (unity-codex-mcp/go-server)  <-- runs on Windows host
|
local named pipe (Windows) + TCP fallback (localhost:9876) with WSL-friendly access
|
v
Unity Editor Package (Packages/com.codex.mcpbridge)
md```

### Components

#### 1. Go Server

- Uses `github.com/mark3labs/mcp-go` for MCP tooling
- Exposes STDIO interface so Codex (inside WSL) can invoke it; the server binary itself runs on Windows and listens to STDIO piped through the console host
- Manages a platform abstraction for Unity transport:
  - **Windows default:** Named pipe via `github.com/Microsoft/go-winio` (reduces port conflicts, better firewall story, works across WSL boundary)
  - **Fallback:** TCP loopback with automatic retry for macOS/Linux
- Handles command correlation with request IDs, timeout policies, and JSON schema validation (using `encoding/json` + `github.com/xeipuuv/gojsonschema` for strict checks)

#### 2. Unity Package

- Assembly definition `CodexMCPBridge.Editor`
- Uses `com.unity.nuget.newtonsoft-json` to parse/emit JSON reliably
- `BridgeClient` implements connection lifecycle (named pipe via `System.IO.Pipes` on Windows, TCP fallback otherwise)
- `CommandRouter` maps tool IDs to strongly typed handlers
- Handlers reside in cohesive classes (`EditorOps`, `AssetOps`, `ShaderOps`, `MeshOps`, `ScreenshotOps`)
- `CodexDiagnosticsWindow` UI showing transport status, traffic logs, and metrics

#### 3. Shared Schema

- `schema/` folder contains JSON Schema definitions for inbound/outbound payloads (`generate_mesh.request.json`, etc.), consumed by both Go (validation) and Unity (for future codegen)

## 4. Tool Catalog (Contracts)

| Tool | Description | Request Schema | Response Schema |
|------|-------------|----------------|-----------------|
| `unity_status` | Report transport/handshake status | `{}` | `{ "connected": bool, "transport": "pipe"\|"tcp", "unityVersion": string?, "projectName": string? }` |
| `execute_unity_command` | Invoke built-in editor operations | `{ "command": string, "args": object }` | `{ "success": bool, "result": object? }` |
| `list_assets` | Query assets with filters | `{ "path": string?, "type": string?, "search": string?, "limit": int? }` | `{ "count": int, "results": [{ "path": string, "guid": string, "type": string, "labels": [string] }] }` |
| `create_gameobject` | Spawn GameObject | `{ "name": string, "components": [string]?, "transform": { "position": [float,float,float]?, ... } }` | `{ "instanceId": int, "hierarchyPath": string, "components": [string] }` |
| `clear_console` | Clear editor console | `{}` | `{ "cleared": bool }` |
| `generate_shader` | Produce shader + material | See §5.2 | See §5.2 |
| `generate_mesh` | Produce mesh asset + GO | See §5.1 | See §5.1 |
| `take_screenshot` | Capture scene/game view | `{ "target": string?, "view": "scene"\|"game"?, "focus": bool?, "resolution": { "width":int, "height":int }? }` | `{ "path": string, "size": { "width":int, "height":int }, "target": string?, "timestamp": string ISO8601 }` |
| `get_project_info` | Return project metadata | `{}` | `{ "projectPath": string, "projectName": string, "unityVersion": string, "activeScene": string }` |

## 5. Advanced Generation Pipelines

### 5.1 Mesh Generation (`generate_mesh`)

**Request Schema:**

```json
{
  "name": "SciFiCar",
  "vertices": [
    { "position": [0.0, 0.0, 0.0], "normal": [0,1,0], "uv": [0,0] },
    ...
  ],
  "triangles": [0, 2, 1, ...],
  "materials": [
    { "submesh": 0, "materialPath": "Assets/Materials/SciFi.mat" }
  ],
  "pivot": "center" | "bottom",
  "collider": "mesh" | "box" | null
}
```

**Unity Handler Flow:**

1. Validate vertex/triangle counts and manifoldness; surface errors array if issues
2. Construct Mesh using arrays (positions, normals, tangents, UVs, colors optional)
3. Optional collider creation per request
4. Write .asset under `Assets/CodexGenerated/Meshes/`
5. Instantiate GameObject in scene with consistent naming
6. Return metadata:

```json
{
  "meshAsset": "Assets/CodexGenerated/Meshes/SciFiCar.asset",
  "gameObject": "SciFiCar",
  "vertexCount": 864,
  "triangleCount": 1728,
  "bounds": { "center":[...], "size":[...] },
  "warnings": [ ... ]
}
```

**Codex Guidance:** Document recommended prompts instructing Codex to produce structured mesh data (suggest referencing canonical coordinate conventions, units, smoothing groups).

### 5.2 Shader Generation (`generate_shader`)

**Request Schema:**

```json
{
  "name": "NeonGlass",
  "pipeline": "urp"|"builtin"|"hdrp",
  "language": "hlsl"|"shadergraph",
  "description": "Transparent neon car paint with fresnel rim...",
  "features": {
    "transparency": true,
    "emission": { "color": [0,1,1], "intensity": 3.5 },
    "procedural": ["scanlines", "glitch"],
    "keywordGuide": [ "fresnel", "clear coat" ]
  },
  "applyTo": "last_created" | null
}
```

**Handler Steps:**

1. Generate shader template using templating package (e.g., text/template on Go side or C# string builder). Provide optional Shader Graph (.shadergraph) support by writing JSON graph definitions
2. Create .shader asset under `Assets/CodexGenerated/Shaders/`
3. Create companion material (`Assets/CodexGenerated/Materials/`)
4. Optionally apply to last created GameObject renderer
5. Run quick validation (ShaderUtil.CompileShader for keywords) and include warnings
6. Response:

```json
{
  "shaderPath": ".../NeonGlass.shader",
  "materialPath": ".../NeonGlass.mat",
  "appliedTo": "SciFiCar",
  "keywords": ["FRESNEL_ON", "EMISSION_ON"],
  "warnings": []
}
```

### 5.3 Screenshot Service

- Support synchronous capture with System.IO.Path sanitized results
- Auto-create `Assets/CodexGenerated/Screenshots/`
- Provide both relative and absolute paths for Codex file analysis

## 6. Reliability & Transport Details

### Connection Strategy

- On Windows, prefer named pipes (`\\\\.\\pipe\\UnityCodexMCP`) to survive antivirus/firewall policies and to be reachable from Codex running inside WSL (WSL can access host named pipes via npiperelay or direct support)
- Heartbeat pings from Go server every 5s; Unity replies with status to keep connection alive. Goal: avoid silent drops; if transport fails, emit reconnection attempts rather than crashing
- Timeout/backoff policy: after 5 failed attempts, surface error to MCP client while keeping server process alive awaiting manual reconnect

### Concurrency

- Go server uses worker goroutines but serializes Unity-bound messages via single channel to maintain main-thread safety on C# side
- Unity handlers marshal results back via EditorApplication.delayCall for thread affinity

### Logging

- Structured logging in Go (zerolog or slog) with log rotation
- Unity Editor console plus optional `CodexMCP.log` under project `Temp/`

### WSL Considerations

- Document launch instructions for Codex running inside WSL (e.g., start server in Windows PowerShell, then from WSL connect through STDIO)
- Provide sample bash launcher that pipes STDIO between WSL and Windows host, mirroring the current working setup so existing workflows keep functioning

## 7. Project Layout (Proposed)

```
unity-codex-mcp/
  README.md
  go-server/
    main.go
    transport/
    tools/
    schemas/
  unity-package/
    package.json
    Editor/
      CodexBridgeClient.cs
      CommandRouter.cs
      handlers/
    Runtime/
      (shared data models, optional)
  docs/
    project-plan.md  <-- (this document)
    schemas.md
    prompts.md
  installers/
    install-windows.ps1
    install-windows.bat
    install.sh
```

## 8. Implementation Roadmap

### 1. Bootstrap

- Initialize repo, add Go module, Unity package skeleton, GitHub Actions for Windows builds
- Import Newtonsoft JSON package into Unity package manifest

### 2. Transport Layer

- Implement Go named pipe server + TCP fallback with WSL-compatible bridging utilities
- Build Unity PipeClient/TcpClient wrapper with detection + reconnection

### 3. Schema & Validation

- Author JSON Schemas for all tool requests/responses
- Implement validation on both sides (Go preflight, Unity post-generation assertions)

### 4. Core Tooling Parity

- Port existing commands with strong typing and structured JSON responses
- Include regression tests via Unity edit-mode test assemblies where possible

### 5. Advanced Generators

- Mesh + shader pipelines with improved templating, asset management, screenshot automation

### 6. Diagnostics UI

- Editor window showing status + logs, manual reconnect, command inspector

### 7. Installers & Packaging

- Windows installer (winget-friendly), codex-focused README with setup steps (including WSL-specific instructions)
- Optional macOS/Linux scripts

### 8. QA & Docs

- Smoke tests on Windows Unity 6.x, confirm Codex (WSL) connectivity
- Finalize documentation, troubleshooting, Codex prompt recipes

## 9. Future Enhancements

- Scene manipulation suite (lighting presets, camera rigs)
- Bidirectional updates (Unity broadcasting scene changes)
- Optional analytics to help Codex learn from editor state
- Asset pipeline integration (Templates for Shader Graph, etc.)

---

**Recommended usage:** "Codex (running via WSL) is strongly recommended as the MCP client for optimal mesh/shader synthesis quality."
