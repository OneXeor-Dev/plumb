package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func mcpCall(t *testing.T, lines ...string) []rpcResponse {
	t.Helper()
	var out, errOut bytes.Buffer
	if code := runMCP(nil, strings.NewReader(strings.Join(lines, "\n")+"\n"), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var resps []rpcResponse
	dec := json.NewDecoder(&out)
	for dec.More() {
		var r rpcResponse
		if err := dec.Decode(&r); err != nil {
			t.Fatal(err)
		}
		resps = append(resps, r)
	}
	return resps
}

func toolText(t *testing.T, r rpcResponse) (string, bool) {
	t.Helper()
	b, _ := json.Marshal(r.Result)
	var res struct {
		IsError bool `json:"isError"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(b, &res); err != nil || len(res.Content) != 1 {
		t.Fatalf("result = %s", b)
	}
	return res.Content[0].Text, res.IsError
}

func call(id int, tool string, args map[string]any) string {
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
	return string(b)
}

// MCP output must equal CLI --json output for every fixture.
func TestMCPEqualsCLI(t *testing.T) {
	cases := []struct {
		tool string
		args map[string]any
		cli  []string
	}{
		{"plumb_discover", map[string]any{"repos": []any{"../../testdata/projects/basic"}}, []string{"discover", "--json", "--repo", "../../testdata/projects/basic"}},
		{"plumb_matrix", map[string]any{"figma_json_path": "../../testdata/figma/card.json", "repos": []any{"../../testdata/projects/basic"}},
			[]string{"matrix", "--json", "--figma-json", "../../testdata/figma/card.json", "--repo", "../../testdata/projects/basic"}},
		{"plumb_matrix", map[string]any{"figma_json_path": "../../testdata/figma/toolbar.json", "repos": []any{"../../testdata/projects/toolbar"}, "expand": true},
			[]string{"matrix", "--json", "--expand", "--figma-json", "../../testdata/figma/toolbar.json", "--repo", "../../testdata/projects/toolbar"}},
		{"plumb_check", map[string]any{"plan_path": "../../testdata/plans/card.plan.json", "repos": []any{"../../testdata/projects/checked"}},
			[]string{"check", "--json", "--plan", "../../testdata/plans/card.plan.json", "--repo", "../../testdata/projects/checked"}},
		{"plumb_check", map[string]any{"plan_path": "../../testdata/plans/toolbar.plan.json", "repos": []any{"../../testdata/projects/toolbar"}},
			[]string{"check", "--json", "--plan", "../../testdata/plans/toolbar.plan.json", "--repo", "../../testdata/projects/toolbar"}},
	}
	for i, c := range cases {
		var want, errOut bytes.Buffer
		run(c.cli, &want, &errOut)
		resps := mcpCall(t, call(i, c.tool, c.args))
		got, isErr := toolText(t, resps[0])
		if isErr || got != want.String() {
			t.Errorf("%s %v: MCP output differs from CLI (error=%v)", c.tool, c.args, isErr)
		}
	}
}

func TestMCPProtocol(t *testing.T) {
	resps := mcpCall(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"nope"}`,
		`not json`,
		call(4, "plumb_check", map[string]any{"plan_path": "does-not-exist.json"}),
		call(5, "plumb_check", map[string]any{"bogus": "x"}),
	)
	if len(resps) != 6 {
		t.Fatalf("want 6 responses (no answer to a notification), got %d", len(resps))
	}
	b, _ := json.Marshal(resps[0].Result)
	if !strings.Contains(string(b), `"protocolVersion":"2025-06-18"`) || !strings.Contains(string(b), `"tools"`) {
		t.Errorf("initialize = %s", b)
	}
	b, _ = json.Marshal(resps[1].Result)
	for _, name := range []string{"plumb_matrix", "plumb_check", "plumb_discover"} {
		if !strings.Contains(string(b), name) {
			t.Errorf("tools/list misses %s", name)
		}
	}
	if resps[2].Error == nil || resps[2].Error.Code != -32601 {
		t.Errorf("unknown method: %+v", resps[2])
	}
	if resps[3].Error == nil || resps[3].Error.Code != -32700 {
		t.Errorf("parse error: %+v", resps[3])
	}
	if text, isErr := toolText(t, resps[4]); !isErr || !strings.Contains(text, "does-not-exist.json") {
		t.Errorf("input error must be a tool error with the CLI message: %q", text)
	}
	if resps[5].Error == nil || resps[5].Error.Code != -32602 {
		t.Errorf("unknown argument: %+v", resps[5])
	}
}
