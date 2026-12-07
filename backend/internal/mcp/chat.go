package mcp

import (
	"encoding/json"
	"net/http"

	"curated-backend/internal/agent/core"
)

// ChatTools serves only a single host-owned chat turn. Authentication and lifetime
// are provided by the private loopback listener; public MCP settings are independent.
func ChatTools(defs []core.ToolDefinition, invoke func(string, json.RawMessage) core.Result) http.Handler {
	tools := make([]map[string]any, 0, len(defs))
	allowed := make(map[string]bool)
	for _, def := range defs {
		allowed[def.Name] = true
		tools = append(tools, map[string]any{"name": def.Name, "description": def.Description, "inputSchema": def.ParamsSchema.JSONSchemaMap()})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Stateless Streamable HTTP transport for a single already-authenticated client.
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var req rpcRequest
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxRequestBodyBytes)).Decode(&req) != nil || req.JSONRPC != "2.0" {
			writeRPCError(w, 400, nil, -32600, "invalid request")
			return
		}
		if len(req.ID) == 0 {
			w.WriteHeader(202)
			return
		}
		var response any
		switch req.Method {
		case "initialize":
			response = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "Curated", "version": core.ToolsetVersion}}
		case "ping":
			response = map[string]any{}
		case "tools/list":
			response = map[string]any{"tools": tools}
		case "tools/call":
			var p struct {
				Name      string
				Arguments json.RawMessage
			}
			if json.Unmarshal(req.Params, &p) != nil || !allowed[p.Name] {
				writeRPCError(w, 200, req.ID, -32602, "unknown chat tool")
				return
			}
			if len(p.Arguments) == 0 {
				p.Arguments = json.RawMessage(`{}`)
			}
			response = formatToolResult(invoke(p.Name, p.Arguments))
		default:
			writeRPCError(w, 200, req.ID, -32601, "unsupported method")
			return
		}
		writeRPCResult(w, req.ID, response)
	})
}
