### Roadmap Notes

1. Structured logging & heartbeat instrumentation (no repo dependency).
2. JSON schema catalog and Go-side validation (no dependency).
3. Tooling parity:
   - `list_assets`
   - `create_gameobject`
   - `clear_console`
   - Dependent on the schema layer for request/response contracts.
4. Diagnostics editor UI (depends on structured logging + heartbeat data).
5. Mesh generation tool (depends on schemas + `create_gameobject`).
6. Shader generation tool (depends on schemas + `create_gameobject` + mesh pipeline).
