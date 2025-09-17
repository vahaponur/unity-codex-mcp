package main

import (
    "bufio"
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "log/slog"
    "net"
    "os"
    "runtime"
    "strings"
    "strconv"
    "sync"
    "time"

    winio "github.com/Microsoft/go-winio"
    "github.com/mark3labs/mcp-go/mcp"
    "github.com/mark3labs/mcp-go/server"
)

// Unity wire protocol (newline-delimited JSON)
type unityCommand struct {
    ID      string                 `json:"id"`
    Command string                 `json:"command"`
    Params  map[string]any         `json:"params,omitempty"`
}

type unityResponse struct {
    ID      string      `json:"id"`
    Success bool        `json:"success"`
    Result  interface{} `json:"result,omitempty"`
    Error   string      `json:"error,omitempty"`
}

type transportKind string

const (
    transportPipe transportKind = "pipe"
    transportTCP  transportKind = "tcp"
)

// UnityBridge manages the single Unity connection and request/response correlation
type UnityBridge struct {
    mu        sync.RWMutex
    conn      net.Conn
    kind      transportKind
    connected bool

    // pending[id] = chan unityResponse
    pending map[string]chan unityResponse
}

func newUnityBridge() *UnityBridge {
    return &UnityBridge{pending: make(map[string]chan unityResponse)}
}

func (b *UnityBridge) setConn(c net.Conn, k transportKind) {
    b.mu.Lock()
    defer b.mu.Unlock()
    if b.conn != nil {
        _ = b.conn.Close()
    }
    b.conn = c
    b.kind = k
    b.connected = true
}

func (b *UnityBridge) closeConn() {
    b.mu.Lock()
    defer b.mu.Unlock()
    if b.conn != nil {
        _ = b.conn.Close()
    }
    b.conn = nil
    b.connected = false
}

func (b *UnityBridge) isConnected() bool {
    b.mu.RLock()
    defer b.mu.RUnlock()
    return b.connected && b.conn != nil
}

func (b *UnityBridge) transport() string {
    b.mu.RLock()
    defer b.mu.RUnlock()
    if !b.connected {
        return ""
    }
    return string(b.kind)
}

func (b *UnityBridge) sendAndWait(ctx context.Context, cmd string, params map[string]any, timeout time.Duration) (*unityResponse, error) {
    if !b.isConnected() {
        return nil, errors.New("Unity not connected")
    }
    id := fmt.Sprintf("%d", time.Now().UnixNano())
    ch := make(chan unityResponse, 1)

    b.mu.Lock()
    b.pending[id] = ch
    conn := b.conn
    b.mu.Unlock()

    // write request
    req := unityCommand{ID: id, Command: cmd, Params: params}
    data, _ := json.Marshal(req)
    if _, err := conn.Write(append(data, '\n'));
        err != nil {
        // cleanup
        b.mu.Lock()
        delete(b.pending, id)
        b.mu.Unlock()
        return nil, fmt.Errorf("write failed: %w", err)
    }

    // wait for response
    t := time.NewTimer(timeout)
    defer t.Stop()
    select {
    case <-ctx.Done():
        b.mu.Lock()
        delete(b.pending, id)
        b.mu.Unlock()
        return nil, ctx.Err()
    case <-t.C:
        b.mu.Lock()
        delete(b.pending, id)
        b.mu.Unlock()
        return nil, errors.New("timeout waiting for Unity response")
    case resp := <-ch:
        return &resp, nil
    }
}

func (b *UnityBridge) readerLoop() {
    b.mu.RLock()
    conn := b.conn
    b.mu.RUnlock()
    if conn == nil {
        return
    }
    reader := bufio.NewReader(conn)
    for {
        line, err := reader.ReadString('\n')
        if err != nil {
            logger.Warn("bridge read error", "err", err)
            b.closeConn()
            return
        }
        line = strings.TrimSpace(line)
        if line == "" {
            continue
        }
        var resp unityResponse
        if err := json.Unmarshal([]byte(line), &resp); err != nil {
            logger.Warn("bridge decode failure", "err", err, "payload", line)
            continue
        }
        b.mu.Lock()
        ch, ok := b.pending[resp.ID]
        if ok {
            delete(b.pending, resp.ID)
        }
        b.mu.Unlock()
        if ok {
            ch <- resp
        } else {
            // unsolicited; ignore or log
            logger.Debug("bridge unsolicited response", "id", resp.ID)
        }
    }
}

var (
    bridge = newUnityBridge()
    logger = slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo, AddSource: true}))
)

func init() {
    slog.SetDefault(logger)
}

// Start listeners: Named pipe (Windows) and TCP fallback
func startUnityListeners(ctx context.Context) {
    if runtime.GOOS == "windows" {
        go listenPipe(ctx)
        if os.Getenv("UNITY_CODEX_ENABLE_TCP") != "" {
            go listenTCP(ctx)
        }
    } else {
        go listenTCP(ctx)
    }
}

func startHeartbeatMonitor(ctx context.Context, interval time.Duration) {
    ticker := time.NewTicker(interval)
    defer ticker.Stop()
    consecutiveFailures := 0
    for {
        select {
        case <-ctx.Done():
            return
        case <-ticker.C:
            if !bridge.isConnected() {
                if consecutiveFailures > 0 {
                    consecutiveFailures = 0
                }
                continue
            }
            heartbeatCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
            resp, err := bridge.sendAndWait(heartbeatCtx, "heartbeat", nil, 3*time.Second)
            cancel()
            if err != nil {
                consecutiveFailures++
                logger.Warn("heartbeat failed", "err", err, "failures", consecutiveFailures)
            } else if !resp.Success {
                consecutiveFailures++
                logger.Warn("heartbeat unsuccessful", "error", resp.Error, "failures", consecutiveFailures)
            } else {
                if consecutiveFailures > 0 {
                    logger.Info("heartbeat recovered", "previousFailures", consecutiveFailures)
                    consecutiveFailures = 0
                }
                continue
            }

            if consecutiveFailures >= 3 {
                logger.Warn("heartbeat failure threshold reached, closing Unity connection", "failures", consecutiveFailures)
                bridge.closeConn()
                consecutiveFailures = 0
            }
        }
    }
}

func ensureSingleInstance() {
    dialer := net.Dialer{Timeout: 500 * time.Millisecond}
    if conn, err := dialer.Dial("tcp", "127.0.0.1:8765"); err == nil {
        _ = conn.Close()
        logger.Error("another Unity Codex MCP server is already running", "addr", "127.0.0.1:8765")
        os.Exit(1)
    }
}

func listenTCP(ctx context.Context) {
    ln, err := net.Listen("tcp", "127.0.0.1:9876")
    if err != nil {
        logger.Error("tcp listener failed", "err", err)
        os.Exit(1)
    }
    logger.Info("tcp listener started", "addr", "127.0.0.1:9876")
    for {
        conn, err := ln.Accept()
        if err != nil {
            select {
            case <-ctx.Done():
                _ = ln.Close()
                return
            default:
                logger.Warn("tcp accept error", "err", err)
                continue
            }
        }
        logger.Info("Unity connected via tcp", "remote", conn.RemoteAddr().String())
        bridge.setConn(conn, transportTCP)
        go bridge.readerLoop()
    }
}

func listenPipe(ctx context.Context) {
    pipeName := `\\.\pipe\UnityCodexMCP`
    cfg := &winio.PipeConfig{
        MessageMode:      false,
        InputBufferSize:  65536,
        OutputBufferSize: 65536,
    }
    for {
        select {
        case <-ctx.Done():
            return
        default:
        }
        ln, err := winio.ListenPipe(pipeName, cfg)
        if err != nil {
            // If permission denied, likely running without admin. Optionally fall back to TCP.
            if strings.Contains(strings.ToLower(err.Error()), "access is denied") {
                logger.Warn("named pipe disabled", "err", err)
                if runtime.GOOS == "windows" {
                    go listenTCP(ctx)
                }
                return
            }
            logger.Warn("named pipe listen error", "err", err)
            time.Sleep(2 * time.Second)
            continue
        }
        logger.Info("named pipe listening", "pipe", pipeName)
        conn, err := ln.Accept()
        if err != nil {
            _ = ln.Close()
            logger.Warn("named pipe accept error", "err", err)
            continue
        }
        logger.Info("Unity connected via named pipe")
        bridge.setConn(conn, transportPipe)
        go bridge.readerLoop()
        _ = ln.Close() // single connection at a time
    }
}

// MCP tool handlers
func toolUnityStatus(map[string]any) (*mcp.CallToolResult, error) {
    connected := bridge.isConnected()
    transport := bridge.transport()
    payload := map[string]any{
        "connected": connected,
        "transport": transport,
    }
    // If connected, try a quick heartbeat for freshness (non-fatal)
    if connected {
        ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
        defer cancel()
        if resp, err := bridge.sendAndWait(ctx, "heartbeat", nil, 2*time.Second); err == nil && resp.Success {
            payload["heartbeat"] = "ok"
        } else {
            payload["heartbeat"] = "timeout"
        }
    }
    b, _ := json.Marshal(payload)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func toolGetProjectInfo(map[string]any) (*mcp.CallToolResult, error) {
    if !bridge.isConnected() {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: "{\"error\":\"unity_not_connected\"}"}}}, nil
    }
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    resp, err := bridge.sendAndWait(ctx, "get_project_info", nil, 10*time.Second)
    if err != nil {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
    }
    b, _ := json.Marshal(resp.Result)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func toolTakeScreenshot(args map[string]any) (*mcp.CallToolResult, error) {
    if !bridge.isConnected() {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: "{\"error\":\"unity_not_connected\"}"}}}, nil
    }
    ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
    defer cancel()
    // Pass through target/focus if provided
    params := map[string]any{}
    if t, ok := args["target"].(string); ok && t != "" { params["target"] = t }
    if f, ok := args["focus"].(bool); ok { params["focus"] = f }
    resp, err := bridge.sendAndWait(ctx, "take_screenshot", params, 20*time.Second)
    if err != nil {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
    }
    b, _ := json.Marshal(resp.Result)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func toolExecuteUnityCommand(args map[string]any) (*mcp.CallToolResult, error) {
    if !bridge.isConnected() {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: "{\"error\":\"unity_not_connected\"}"}}}, nil
    }
    command, _ := args["command"].(string)
    rawParams, _ := args["args"].(map[string]any)
    ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
    defer cancel()
    resp, err := bridge.sendAndWait(ctx, command, rawParams, 15*time.Second)
    if err != nil {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
    }
    b, _ := json.Marshal(resp.Result)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func toolListAssets(args map[string]any) (*mcp.CallToolResult, error) {
    if !bridge.isConnected() {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: "{\"error\":\"unity_not_connected\"}"}}}, nil
    }
    params := map[string]any{}
    if v, ok := args["path"].(string); ok && v != "" { params["path"] = v }
    if v, ok := args["type"].(string); ok && v != "" { params["type"] = v }
    if v, ok := args["search"].(string); ok && v != "" { params["search"] = v }
    if v, ok := args["limit"].(string); ok && v != "" {
        // parse to int if possible; pass as string otherwise
        if n, err := strconv.Atoi(v); err == nil { params["limit"] = n } else { params["limit"] = v }
    }
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    resp, err := bridge.sendAndWait(ctx, "list_assets", params, 10*time.Second)
    if err != nil {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
    }
    b, _ := json.Marshal(resp.Result)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func toolCreateGameObject(args map[string]any) (*mcp.CallToolResult, error) {
    if !bridge.isConnected() {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: "{\"error\":\"unity_not_connected\"}"}}}, nil
    }
    // Pass through name/components/transform directly
    params := map[string]any{}
    if v, ok := args["name"].(string); ok && v != "" { params["name"] = v } else {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: "{\"error\":\"missing_name\"}"}}}, nil
    }
    // components may be a comma-separated string
    if v, ok := args["components"].(string); ok && v != "" { params["components"] = v }
    // transform may arrive as JSON string; try to decode to map
    if v, ok := args["transform"].(string); ok && v != "" {
        var tm map[string]any
        if err := json.Unmarshal([]byte(v), &tm); err == nil {
            params["transform"] = tm
        }
    }
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    resp, err := bridge.sendAndWait(ctx, "create_gameobject", params, 10*time.Second)
    if err != nil {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
    }
    b, _ := json.Marshal(resp.Result)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func toolClearConsole(map[string]any) (*mcp.CallToolResult, error) {
    if !bridge.isConnected() {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: "{\"error\":\"unity_not_connected\"}"}}}, nil
    }
    ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
    defer cancel()
    resp, err := bridge.sendAndWait(ctx, "clear_console", nil, 3*time.Second)
    if err != nil {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
    }
    b, _ := json.Marshal(resp.Result)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func toolGenerateMesh(args map[string]any) (*mcp.CallToolResult, error) {
    if !bridge.isConnected() {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: "{\"error\":\"unity_not_connected\"}"}}}, nil
    }
    params := map[string]any{}
    if v, ok := args["name"].(string); ok && v != "" { params["name"] = v }
    if v, ok := args["vertices"].(string); ok && v != "" { params["vertices"] = v }
    if v, ok := args["triangles"].(string); ok && v != "" { params["triangles"] = v }
    if v, ok := args["collider"].(string); ok && v != "" { params["collider"] = v }
    if v, ok := args["materialPath"].(string); ok && v != "" { params["materialPath"] = v }
    ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
    defer cancel()
    resp, err := bridge.sendAndWait(ctx, "generate_mesh", params, 20*time.Second)
    if err != nil {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
    }
    b, _ := json.Marshal(resp.Result)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func registerTools(s *server.MCPServer) {
    // unity_status
    s.AddTool(mcp.NewTool("unity_status", mcp.WithDescription("Report Unity connection/transport status")), toolUnityStatus)
    // get_project_info
    s.AddTool(mcp.NewTool("get_project_info", mcp.WithDescription("Unity project metadata")), toolGetProjectInfo)
    // take_screenshot
    st := mcp.NewTool("take_screenshot",
        mcp.WithDescription("Capture scene or target GameObject"),
        mcp.WithString("target", mcp.Description("GameObject name (optional)")),
        mcp.WithBoolean("focus", mcp.Description("Focus camera on target (default true)")),
    )
    s.AddTool(st, toolTakeScreenshot)
    // execute_unity_command
    et := mcp.NewTool("execute_unity_command",
        mcp.WithDescription("Execute a built-in Unity command"),
        mcp.WithString("command", mcp.Required(), mcp.Description("Unity command name")),
    )
    s.AddTool(et, toolExecuteUnityCommand)

    // list_assets
    lat := mcp.NewTool("list_assets",
        mcp.WithDescription("List assets with optional filters"),
        mcp.WithString("path", mcp.Description("Restrict to folder (e.g., Assets/Models)")),
        mcp.WithString("type", mcp.Description("Unity type filter, e.g. Material, Texture2D")),
        mcp.WithString("search", mcp.Description("Free-text search or name filter")),
        mcp.WithString("limit", mcp.Description("Max results (default 100)")),
    )
    s.AddTool(lat, toolListAssets)

    // create_gameobject
    cgt := mcp.NewTool("create_gameobject",
        mcp.WithDescription("Create GameObject with optional components and transform"),
        mcp.WithString("name", mcp.Required(), mcp.Description("GameObject name")),
        mcp.WithString("components", mcp.Description("Comma-separated component type names (or JSON array)")),
        mcp.WithString("transform", mcp.Description("Transform object as JSON {position:[x,y,z],rotation:[x,y,z],scale:[x,y,z]}")),
    )
    s.AddTool(cgt, toolCreateGameObject)

    // clear_console
    cct := mcp.NewTool("clear_console", mcp.WithDescription("Clear the Unity Editor console"))
    s.AddTool(cct, toolClearConsole)

    // generate_mesh
    gmt := mcp.NewTool("generate_mesh",
        mcp.WithDescription("Generate mesh from vertex and triangle data - AI provides the geometry"),
        mcp.WithString("name", mcp.Required(), mcp.Description("Name for the mesh object")),
        mcp.WithString("vertices", mcp.Required(), mcp.Description("Vertex data as JSON array of {x,y,z} objects")),
        mcp.WithString("triangles", mcp.Required(), mcp.Description("Triangle indices as JSON array")),
        mcp.WithString("collider", mcp.Description("mesh | box | (none)")),
        mcp.WithString("materialPath", mcp.Description("Optional material asset path to assign")),
    )
    s.AddTool(gmt, toolGenerateMesh)
}

func main() {
    logger.Info("Unity Codex MCP server starting", "version", "0.1.0")

    // For Windows: prefer embedding an app manifest (requireAdministrator)
    // to avoid runtime restarts. See README for windres/app.syso steps.

    ensureSingleInstance()

    // Start Unity transport listeners
    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()
    startUnityListeners(ctx)
    go startHeartbeatMonitor(ctx, 5*time.Second)
    go listenProxy(ctx)

    // Create MCP stdio server
    s := server.NewMCPServer("Unity Codex MCP", "0.1.0", server.WithLogging())
    registerTools(s)

    // Serve stdio (Codex/agent connects via stdio)
    if err := server.ServeStdio(s); err != nil {
        logger.Error("MCP stdio server error", "err", err)
        os.Exit(1)
    }
}

// listenProxy accepts local TCP (127.0.0.1:8765) requests from a stdio proxy
// Each line is a JSON unityCommand. Responds with unityResponse.
func listenProxy(ctx context.Context) {
    addr := "127.0.0.1:8765"
    ln, err := net.Listen("tcp", addr)
    if err != nil {
        logger.Error("proxy listener failed", "addr", addr, "err", err)
        os.Exit(1)
    }
    logger.Info("proxy listener started", "addr", addr)
    for {
        conn, err := ln.Accept()
        if err != nil {
            select {
            case <-ctx.Done():
                _ = ln.Close()
                return
            default:
                logger.Warn("proxy accept error", "err", err)
                continue
            }
        }
        go handleProxyConn(conn)
    }
}

func handleProxyConn(conn net.Conn) {
    defer conn.Close()
    rd := bufio.NewReader(conn)
    for {
        line, err := rd.ReadString('\n')
        if err != nil {
            return
        }
        line = strings.TrimSpace(line)
        if line == "" { continue }
        var cmd unityCommand
        if err := json.Unmarshal([]byte(line), &cmd); err != nil {
            continue
        }
        var out unityResponse
        out.ID = cmd.ID
        if cmd.Command == "unity_status" {
            // produce status similar to tool
            payload := map[string]any{
                "connected": bridge.isConnected(),
                "transport": bridge.transport(),
            }
            if bridge.isConnected() {
                ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
                if resp, err := bridge.sendAndWait(ctx, "heartbeat", nil, 2*time.Second); err == nil && resp.Success {
                    payload["heartbeat"] = "ok"
                } else {
                    payload["heartbeat"] = "timeout"
                }
                cancel()
            }
            out.Success = true
            out.Result = payload
        } else {
            // forward to Unity
            timeout := 15 * time.Second
            if cmd.Command == "take_screenshot" { timeout = 20 * time.Second }
            ctx, cancel := context.WithTimeout(context.Background(), timeout)
            resp, err := bridge.sendAndWait(ctx, cmd.Command, cmd.Params, timeout)
            cancel()
            if err != nil {
                out.Success = false
                out.Error = err.Error()
            } else {
                out.Success = resp.Success
                out.Result = resp.Result
                out.Error = resp.Error
            }
        }
        b, _ := json.Marshal(out)
        _, _ = conn.Write(append(b, '\n'))
    }
}
