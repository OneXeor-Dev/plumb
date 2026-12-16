package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// mcpTool is one tool `plumb mcp` serves. Each maps to a CLI command run
// with --json, so MCP output is the CLI output byte for byte.
type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	command     string
	flags       map[string]string // argument -> CLI flag
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

var mcpTools = []mcpTool{
	{
		Name:        "plumb_matrix",
		Description: "Turn a Figma frame into a per-element table of exact values matched to the design-system tokens, icons and components of a repository, per platform (Android, iOS). Returns the plumb matrix JSON; fill its anchors to make a plan for plumb_check.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{
			"figma":           str("<file-key>:<node-id>[,<node-id>...] or a Figma URL; needs FIGMA_TOKEN in the server environment"),
			"figma_json_path": str("path to a saved GET /v1/files/:key/nodes response, instead of figma"),
			"repos":           map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "repository roots, the first one is the main repository (default: the server's working directory)"},
			"expand":          map[string]any{"type": "boolean", "description": "also report layers inside component instances"},
			"config_path":     str("path to a design-system contract (plumb.toml): role files per platform, Figma components mapped to code components, off-scale policy; default plumb.toml at the root of the first repository"),
			"variables_path":  str("path to a JSON object of Figma variable name -> value (e.g. the Figma MCP server's get_variable_defs output for the frame); names colours and lengths bound to variables, which the REST API gives only as ids"),
		}},
		command: "matrix",
		flags:   map[string]string{"figma": "--figma", "figma_json_path": "--figma-json", "repos": "--repo", "expand": "--expand", "variables_path": "--variables", "config_path": "--config"},
	},
	{
		Name:        "plumb_check",
		Description: "Check UI code against a plan (the plumb matrix JSON with anchors filled). Returns findings, per-property checks and a summary; anything not provable is reported as not checked with the reason.",
		InputSchema: map[string]any{"type": "object", "required": []string{"plan_path"}, "properties": map[string]any{
			"plan_path":   str("path to the plan file"),
			"config_path": str("path to the design-system contract (plumb.toml) used for the matrix; default plumb.toml at the root of the first repository"),
			"repos":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "repository roots, the first one is the main repository (default: the server's working directory)"},
		}},
		command: "check",
		flags:   map[string]string{"plan_path": "--plan", "repos": "--repo", "config_path": "--config"},
	},
	{
		Name:        "plumb_discover",
		Description: "List the design system found in a repository: text styles, colours, spacing, radius, icons and components for Android and iOS, with what could not be evaluated.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{
			"repos":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "repository roots, the first one is the main repository (default: the server's working directory)"},
			"config_path": str("path to a design-system contract (plumb.toml); default plumb.toml at the root of the first repository"),
		}},
		command: "discover",
		flags:   map[string]string{"repos": "--repo", "config_path": "--config"},
	},
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// runMCP serves MCP over stdio: one JSON-RPC message per line.
func runMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(stderr, "plumb mcp: takes no arguments")
		return 2
	}
	in := bufio.NewScanner(stdin)
	in.Buffer(make([]byte, 1<<20), 64<<20)
	enc := json.NewEncoder(stdout)
	for in.Scan() {
		line := bytes.TrimSpace(in.Bytes())
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		if len(req.ID) == 0 {
			continue // a notification needs no answer
		}
		resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
		resp.Result, resp.Error = handle(req)
		_ = enc.Encode(resp)
	}
	return 0
}

func handle(req rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		return map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "plumb", "version": version},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": mcpTools}, nil
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{Code: -32602, Message: "invalid params"}
		}
		return callTool(p.Name, p.Arguments)
	}
	return nil, &rpcError{Code: -32601, Message: "method not found: " + req.Method}
}

// callTool runs the CLI command behind a tool. Findings (exit 1) are a
// normal result; a usage or input error (exit 2) is a tool error carrying
// the CLI's message.
func callTool(name string, arguments map[string]any) (any, *rpcError) {
	var tool *mcpTool
	for i := range mcpTools {
		if mcpTools[i].Name == name {
			tool = &mcpTools[i]
		}
	}
	if tool == nil {
		return nil, &rpcError{Code: -32602, Message: "unknown tool: " + name}
	}
	argv := []string{tool.command, "--json"}
	for key, v := range arguments {
		flag, ok := tool.flags[key]
		if !ok {
			return nil, &rpcError{Code: -32602, Message: "unknown argument: " + key}
		}
		switch v := v.(type) {
		case string:
			argv = append(argv, flag, v)
		case bool:
			if v {
				argv = append(argv, flag)
			}
		case []any:
			for _, x := range v {
				s, ok := x.(string)
				if !ok {
					return nil, &rpcError{Code: -32602, Message: "argument " + key + " must hold strings"}
				}
				argv = append(argv, flag, s)
			}
		default:
			return nil, &rpcError{Code: -32602, Message: "argument " + key + " must be a string, boolean or list of strings"}
		}
	}
	var out, errOut bytes.Buffer
	code := run(argv, &out, &errOut)
	if code == 2 {
		return map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": strings.TrimSpace(errOut.String())}}}, nil
	}
	return map[string]any{"content": []map[string]any{{"type": "text", "text": out.String()}}}, nil
}
