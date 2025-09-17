package main

import (
    "bufio"
    "encoding/json"
    "fmt"
    "log"
    "net"
    "os"
    "time"

    "github.com/mark3labs/mcp-go/mcp"
    "github.com/mark3labs/mcp-go/server"
)

type proxyCmd struct {
    ID      string                 `json:"id"`
    Command string                 `json:"command"`
    Params  map[string]interface{} `json:"params,omitempty"`
}
type proxyResp struct {
    ID      string      `json:"id"`
    Success bool        `json:"success"`
    Result  interface{} `json:"result,omitempty"`
    Error   string      `json:"error,omitempty"`
}

func callProxy(command string, params map[string]interface{}, timeout time.Duration) (*proxyResp, error) {
    conn, err := net.Dial("tcp", "127.0.0.1:8765")
    if err != nil {
        return nil, fmt.Errorf("service unavailable: %w", err)
    }
    defer conn.Close()
    id := fmt.Sprintf("%d", time.Now().UnixNano())
    req := proxyCmd{ID: id, Command: command, Params: params}
    data, _ := json.Marshal(req)
    if _, err := conn.Write(append(data, '\n')); err != nil {
        return nil, err
    }
    rd := bufio.NewReader(conn)
    conn.SetReadDeadline(time.Now().Add(timeout))
    line, err := rd.ReadString('\n')
    if err != nil {
        return nil, err
    }
    var resp proxyResp
    if err := json.Unmarshal([]byte(line), &resp); err != nil {
        return nil, err
    }
    if resp.ID != id {
        return nil, fmt.Errorf("mismatched response id")
    }
    return &resp, nil
}

func toolUnityStatus(map[string]interface{}) (*mcp.CallToolResult, error) {
    resp, err := callProxy("unity_status", nil, 3*time.Second)
    if err != nil {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
    }
    b, _ := json.Marshal(resp.Result)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func toolGetProjectInfo(map[string]interface{}) (*mcp.CallToolResult, error) {
    resp, err := callProxy("get_project_info", nil, 10*time.Second)
    if err != nil {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
    }
    b, _ := json.Marshal(resp.Result)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func toolTakeScreenshot(args map[string]interface{}) (*mcp.CallToolResult, error) {
    params := map[string]interface{}{}
    if t, ok := args["target"].(string); ok && t != "" { params["target"] = t }
    if f, ok := args["focus"].(bool); ok { params["focus"] = f }
    resp, err := callProxy("take_screenshot", params, 20*time.Second)
    if err != nil {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
    }
    b, _ := json.Marshal(resp.Result)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func toolExecuteUnityCommand(args map[string]interface{}) (*mcp.CallToolResult, error) {
    command, _ := args["command"].(string)
    rawParams := map[string]interface{}{}
    if p, ok := args["args"].(map[string]interface{}); ok { rawParams = p }
    // unify into single-level command to service
    if command == "" {
        return nil, fmt.Errorf("missing 'command'")
    }
    rawParams["command"] = command
    resp, err := callProxy("execute_unity_command", rawParams, 15*time.Second)
    if err != nil {
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
    }
    b, _ := json.Marshal(resp.Result)
    return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
}

func registerTools(s *server.MCPServer) {
    s.AddTool(mcp.NewTool("unity_status", mcp.WithDescription("Unity service status")), toolUnityStatus)
    s.AddTool(mcp.NewTool("get_project_info", mcp.WithDescription("Unity project metadata")), toolGetProjectInfo)
    st := mcp.NewTool("take_screenshot",
        mcp.WithDescription("Capture scene or target GameObject"),
        mcp.WithString("target", mcp.Description("GameObject name (optional)")),
        mcp.WithBoolean("focus", mcp.Description("Focus camera on target (default true)")),
    )
    s.AddTool(st, toolTakeScreenshot)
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
    s.AddTool(lat, func(args map[string]interface{}) (*mcp.CallToolResult, error) {
        params := map[string]interface{}{}
        if v, ok := args["path"].(string); ok && v != "" { params["path"] = v }
        if v, ok := args["type"].(string); ok && v != "" { params["type"] = v }
        if v, ok := args["search"].(string); ok && v != "" { params["search"] = v }
        if v, ok := args["limit"].(string); ok && v != "" { params["limit"] = v }
        resp, err := callProxy("list_assets", params, 10*time.Second)
        if err != nil {
            return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
        }
        b, _ := json.Marshal(resp.Result)
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
    })

    // create_gameobject
    cgt := mcp.NewTool("create_gameobject",
        mcp.WithDescription("Create GameObject with optional components and transform"),
        mcp.WithString("name", mcp.Required(), mcp.Description("GameObject name")),
        mcp.WithString("components", mcp.Description("Comma-separated component names (or JSON array)")),
        mcp.WithString("transform", mcp.Description("Transform object as JSON")),
    )
    s.AddTool(cgt, func(args map[string]interface{}) (*mcp.CallToolResult, error) {
        params := map[string]interface{}{}
        if v, ok := args["name"].(string); ok && v != "" { params["name"] = v }
        if v, ok := args["components"].(string); ok { params["components"] = v }
        if v, ok := args["transform"].(string); ok { params["transform"] = v }
        resp, err := callProxy("create_gameobject", params, 10*time.Second)
        if err != nil {
            return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
        }
        b, _ := json.Marshal(resp.Result)
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
    })

    // clear_console
    cct := mcp.NewTool("clear_console", mcp.WithDescription("Clear the Unity Editor console"))
    s.AddTool(cct, func(map[string]interface{}) (*mcp.CallToolResult, error) {
        resp, err := callProxy("clear_console", nil, 3*time.Second)
        if err != nil {
            return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
        }
        b, _ := json.Marshal(resp.Result)
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
    })

    // generate_mesh
    gmt := mcp.NewTool("generate_mesh",
        mcp.WithDescription("Generate mesh from vertex and triangle data - AI provides the geometry"),
        mcp.WithString("name", mcp.Required(), mcp.Description("Name for the mesh object")),
        mcp.WithString("vertices", mcp.Required(), mcp.Description("Vertex data as JSON array of {x,y,z} objects")),
        mcp.WithString("triangles", mcp.Required(), mcp.Description("Triangle indices as JSON array")),
        mcp.WithString("collider", mcp.Description("mesh | box | (none)")),
        mcp.WithString("materialPath", mcp.Description("Optional material asset path to assign")),
    )
    s.AddTool(gmt, func(args map[string]interface{}) (*mcp.CallToolResult, error) {
        params := map[string]interface{}{}
        if v, ok := args["name"].(string); ok { params["name"] = v }
        if v, ok := args["vertices"].(string); ok { params["vertices"] = v }
        if v, ok := args["triangles"].(string); ok { params["triangles"] = v }
        if v, ok := args["collider"].(string); ok { params["collider"] = v }
        if v, ok := args["materialPath"].(string); ok { params["materialPath"] = v }
        resp, err := callProxy("generate_mesh", params, 20*time.Second)
        if err != nil {
            return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: fmt.Sprintf("{\"error\":\"%v\"}", err)}}}, nil
        }
        b, _ := json.Marshal(resp.Result)
        return &mcp.CallToolResult{Content: []any{mcp.TextContent{Type: "text", Text: string(b)}}}, nil
    })
}

func main() {
    s := server.NewMCPServer("Unity Codex MCP (proxy)", "0.1.0", server.WithLogging())
    registerTools(s)
    if err := server.ServeStdio(s); err != nil {
        log.Printf("stdio-proxy error: %v", err)
        os.Exit(1)
    }
}
