package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMCPToolCurlsToProcess(t *testing.T) {
	curls := []string{
		`curl -X POST 'https://api.example.com/items' -H 'Content-Type: application/json' --data-raw '{"name":"test"}'`,
		`curl 'https://api.example.com/items/latest' -H 'Accept: application/json'`,
	}

	result := CurlsToProcess("create_and_check", curls, 0)

	if result.Name != "create_and_check" {
		t.Errorf("expected name create_and_check, got %s", result.Name)
	}
	if len(result.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(result.Steps))
	}
	if result.Steps[0].Request.Method != "POST" {
		t.Errorf("step 0: expected POST, got %s", result.Steps[0].Request.Method)
	}
	if result.Steps[1].Request.Method != "GET" {
		t.Errorf("step 1: expected GET, got %s", result.Steps[1].Request.Method)
	}
}

func TestMCPToolCurlsToProcessWithWait(t *testing.T) {
	curls := []string{
		`curl -X POST 'https://api.example.com/items' --data-raw '{}'`,
		`curl 'https://api.example.com/items/1'`,
	}

	result := CurlsToProcess("with_wait", curls, 2000)

	if len(result.Steps) != 3 {
		t.Fatalf("expected 3 steps (req+wait+req), got %d", len(result.Steps))
	}
	if result.Steps[1].WaitMs != 2000 {
		t.Errorf("expected wait 2000ms, got %d", result.Steps[1].WaitMs)
	}
}

func TestMCPToolProcessToDSL(t *testing.T) {
	process := ProcessConfig{
		Name: "my_flow",
		Steps: []ProcessStep{
			{Request: RequestConfig{Method: "POST", URL: "https://api.example.com/items", Headers: []Header{{Key: "Content-Type", Value: "application/json"}}, Body: `{"name":"test"}`}},
			{WaitMs: 1000},
			{Request: RequestConfig{Method: "GET", URL: "https://api.example.com/items/latest"}},
		},
	}
	phases := []Phase{{FromSecond: 0, ToSecond: 10, RPS: 5, Distribution: DistUniform}}

	dsl := ProcessToDSL(process, phases, nil)

	if !strings.Contains(dsl, "PROCESS my_flow:") {
		t.Error("missing PROCESS declaration")
	}
	if !strings.Contains(dsl, "POST https://api.example.com/items") {
		t.Error("missing POST step")
	}
	if !strings.Contains(dsl, "wait 1000") {
		t.Error("missing wait step")
	}
	if !strings.Contains(dsl, "GET https://api.example.com/items/latest") {
		t.Error("missing GET step")
	}
	if !strings.Contains(dsl, "phase 0-10s, rps:5, dist:uniform") {
		t.Error("missing phase")
	}
	if !strings.Contains(dsl, "END") {
		t.Error("missing END")
	}
}

func TestMCPToolProcessToDSLWithVariables(t *testing.T) {
	process := ProcessConfig{
		Name: "flow",
		Steps: []ProcessStep{
			{Request: RequestConfig{Method: "GET", URL: "{base}/health"}},
		},
	}
	phases := []Phase{{FromSecond: 0, ToSecond: 5, RPS: 1, Distribution: DistUniform}}
	vars := map[string]string{"base": "https://api.example.com"}

	dsl := ProcessToDSL(process, phases, vars)

	if !strings.Contains(dsl, `set base: "https://api.example.com"`) {
		t.Error("missing variable declaration")
	}
}

func TestMCPToolBuildFullConfig(t *testing.T) {
	params := MCPBuildParams{
		Curls:        []string{`curl 'https://api.example.com/health'`},
		ProcessName:  "health_check",
		Mode:         "sequential",
		DurationSecs: 10,
		RPS:          5,
		Distribution: "uniform",
	}

	result, err := BuildLoadTest(params)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result.Script, "PROCESS health_check:") {
		t.Error("missing process in script")
	}
	if !strings.Contains(result.Script, "phase 0-10s, rps:5, dist:uniform") {
		t.Error("missing phase in script")
	}
}

func TestMCPToolBuildParallelConfig(t *testing.T) {
	params := MCPBuildParams{
		Curls:        []string{`curl 'https://api.example.com/health'`},
		ProcessName:  "blast",
		Mode:         "parallel",
		DurationSecs: 5,
		RPS:          100,
		Distribution: "burst",
	}

	result, err := BuildLoadTest(params)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result.Script, "dist:burst") {
		t.Error("missing burst distribution in script")
	}
}

func TestMCPGetGuide(t *testing.T) {
	guide := GetMCPGuide()
	requiredParts := []string{
		"load tester",
		"sequential",
		"parallel",
		"curl",
		"phase",
		"variable",
		"ramp",
	}
	for _, part := range requiredParts {
		if !strings.Contains(strings.ToLower(guide), part) {
			t.Errorf("guide missing keyword: %q", part)
		}
	}
}

func TestMCPBuildRequestScript(t *testing.T) {
	params := MCPRequestScriptParams{
		Method:  "POST",
		URL:     "https://api.example.com/items",
		Headers: map[string]string{"Content-Type": "application/json", "Authorization": "Bearer token123"},
		Body:    `{"name":"widget"}`,
		Phases: []MCPPhaseParams{
			{FromSec: 0, ToSec: 10, RPS: 5, Distribution: "uniform"},
			{FromSec: 10, ToSec: 30, RPS: 5, RPSEnd: 50, Distribution: "ramp"},
		},
	}
	script := BuildRequestScript(params)

	if !strings.Contains(script, "POST https://api.example.com/items") {
		t.Error("missing request line")
	}
	if !strings.Contains(script, "header Content-Type: application/json") {
		t.Error("missing Content-Type header")
	}
	if !strings.Contains(script, "header Authorization: Bearer token123") {
		t.Error("missing Authorization header")
	}
	if !strings.Contains(script, `body {"name":"widget"}`) {
		t.Error("missing body")
	}
	if !strings.Contains(script, "phase 0-10s, rps:5, dist:uniform") {
		t.Error("missing uniform phase")
	}
	if !strings.Contains(script, "phase 10-30s, rps:5-50, dist:ramp") {
		t.Error("missing ramp phase")
	}
}

func TestMCPBuildProcessScript(t *testing.T) {
	params := MCPProcessScriptParams{
		Name: "order_flow",
		Steps: []MCPStepParams{
			{
				Type:    "request",
				Method:  "POST",
				URL:     "{base}/orders",
				Headers: map[string]string{"Content-Type": "application/json"},
				Body:    `{"item":"{item_name}"}`,
				Assertions: []MCPAssertionParams{
					{Source: "status", Op: "eq", Value: "201"},
				},
				ExpectStatus: 201,
			},
			{Type: "wait", WaitMs: 2000},
			{Type: "echo", Message: "verifying order..."},
			{
				Type:   "request",
				Method: "GET",
				URL:    "{base}/orders/latest",
				Assertions: []MCPAssertionParams{
					{Source: "status", Op: "eq", Value: "200"},
					{Source: "body", Op: "contains", Value: "widget"},
				},
			},
		},
		Variables: map[string]string{"base": "https://api.example.com", "item_name": "widget"},
		CSVData:   "item_name\nwidget\ngadget\n",
		Phases:    []MCPPhaseParams{{FromSec: 0, ToSec: 10, RPS: 2, Distribution: "uniform"}},
	}

	script := BuildProcessScript(params)

	if !strings.Contains(script, `set base: "https://api.example.com"`) {
		t.Error("missing base variable")
	}
	if !strings.Contains(script, "PROCESS order_flow:") {
		t.Error("missing PROCESS declaration")
	}
	if !strings.Contains(script, "POST {base}/orders") {
		t.Error("missing POST step")
	}
	if !strings.Contains(script, "assert status eq 201") {
		t.Error("missing assertion")
	}
	if !strings.Contains(script, "wait 2000") {
		t.Error("missing wait")
	}
	if !strings.Contains(script, "echo: verifying order...") {
		t.Error("missing echo")
	}
	if !strings.Contains(script, "assert body contains widget") {
		t.Error("missing body assertion")
	}
	if !strings.Contains(script, "DATA csv:") {
		t.Error("missing DATA block")
	}
	if !strings.Contains(script, "item_name") {
		t.Error("missing CSV header")
	}
	if !strings.Contains(script, "phase 0-10s, rps:2, dist:uniform") {
		t.Error("missing phase")
	}
}

func TestMCPAddVariables(t *testing.T) {
	script := `POST https://api.example.com/items
  header Authorization: Bearer my-secret-token
  body {"name":"test"}

GET https://api.example.com/items/latest
  header Authorization: Bearer my-secret-token

phase 0-10s, rps:5, dist:uniform`

	vars := map[string]string{
		"base":  "https://api.example.com",
		"token": "my-secret-token",
	}

	result := AddVariablesToScript(script, vars)

	if !strings.Contains(result, `set base: "https://api.example.com"`) {
		t.Error("missing base variable declaration")
	}
	if !strings.Contains(result, `set token: "my-secret-token"`) {
		t.Error("missing token variable declaration")
	}
	if !strings.Contains(result, "{base}/items") {
		t.Error("URL not replaced with variable")
	}
	if !strings.Contains(result, "Bearer {token}") {
		t.Error("token not replaced with variable")
	}
	if strings.Contains(result, "https://api.example.com/items") {
		t.Error("original URL should be replaced")
	}
}

func TestMCPAddAssertions(t *testing.T) {
	script := `PROCESS my_flow:

POST https://api.example.com/items
  header Content-Type: application/json
  body {"name":"test"}

GET https://api.example.com/items/latest

END

phase 0-10s, rps:5, dist:uniform`

	assertions := []MCPAssertionParams{
		{Source: "status", Op: "eq", Value: "200"},
		{Source: "body", Op: "contains", Value: "latest"},
	}

	result := AddAssertionsToStep(script, "GET https://api.example.com/items/latest", assertions)

	if !strings.Contains(result, "  assert status eq 200") {
		t.Error("missing status assertion")
	}
	if !strings.Contains(result, "  assert body contains latest") {
		t.Error("missing body assertion")
	}
}

func TestMCPCallBuildRequestScript(t *testing.T) {
	args, _ := json.Marshal(map[string]any{
		"method": "GET",
		"url":    "https://example.com/health",
		"phases": []map[string]any{{"from_sec": 0, "to_sec": 5, "rps": 10, "distribution": "uniform"}},
	})
	result, err := CallMCPTool("build_request_script", args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "GET https://example.com/health") {
		t.Error("expected request in result")
	}
}

func TestMCPCallBuildProcessScript(t *testing.T) {
	args, _ := json.Marshal(map[string]any{
		"name": "test_proc",
		"steps": []map[string]any{
			{"type": "request", "method": "GET", "url": "https://example.com/api"},
		},
		"phases": []map[string]any{{"from_sec": 0, "to_sec": 5, "rps": 1, "distribution": "uniform"}},
	})
	result, err := CallMCPTool("build_process_script", args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "PROCESS test_proc:") {
		t.Error("expected process in result")
	}
}

func TestMCPCallAddVariables(t *testing.T) {
	args, _ := json.Marshal(map[string]any{
		"script":    "GET https://api.example.com/health\n\nphase 0-5s, rps:1, dist:uniform",
		"variables": map[string]string{"base": "https://api.example.com"},
	})
	result, err := CallMCPTool("add_variables", args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "{base}/health") {
		t.Error("expected variable replacement in result")
	}
}

func TestMCPCallAddAssertions(t *testing.T) {
	args, _ := json.Marshal(map[string]any{
		"script":     "GET https://example.com/api\n\nphase 0-5s, rps:1, dist:uniform",
		"step_line":  "GET https://example.com/api",
		"assertions": []map[string]string{{"source": "status", "op": "eq", "value": "200"}},
	})
	result, err := CallMCPTool("add_assertions", args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "assert status eq 200") {
		t.Error("expected assertion in result")
	}
}

func TestMCPListToolsIncludesNewTools(t *testing.T) {
	tools := ListMCPTools()
	names := make(map[string]bool)
	for _, tool := range tools {
		names[tool.Name] = true
	}
	required := []string{
		"guide", "parse_curls", "build_load_test", "explain_script", "validate_script",
		"build_request_script", "build_process_script", "add_variables", "add_assertions",
	}
	for _, name := range required {
		if !names[name] {
			t.Errorf("missing tool: %s", name)
		}
	}
}

func TestMCPCallTool(t *testing.T) {
	args, _ := json.Marshal(map[string]any{
		"curls":         []string{`curl 'https://example.com/api'`},
		"process_name":  "test_flow",
		"mode":          "sequential",
		"duration_secs": 10,
		"rps":           5,
		"distribution":  "uniform",
	})

	result, err := CallMCPTool("build_load_test", args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "PROCESS test_flow:") {
		t.Error("expected script in result")
	}
}
