package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

type MCPTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type MCPBuildParams struct {
	Curls        []string          `json:"curls"`
	ProcessName  string            `json:"process_name"`
	Mode         string            `json:"mode"`
	DurationSecs int               `json:"duration_secs"`
	RPS          int               `json:"rps"`
	RPSEnd       int               `json:"rps_end,omitempty"`
	Distribution string            `json:"distribution"`
	WaitBetween  int               `json:"wait_between_ms,omitempty"`
	Variables    map[string]string `json:"variables,omitempty"`
}

type MCPBuildResult struct {
	Script  string `json:"script"`
	Summary string `json:"summary"`
}

func CurlsToProcess(name string, curls []string, waitBetweenMs int) ProcessConfig {
	var steps []ProcessStep
	for i, curl := range curls {
		req, err := ParseCurl(curl)
		if err != nil {
			continue
		}
		steps = append(steps, ProcessStep{Request: req})
		if waitBetweenMs > 0 && i < len(curls)-1 {
			steps = append(steps, ProcessStep{WaitMs: waitBetweenMs})
		}
	}
	return ProcessConfig{Name: name, Steps: steps}
}

func ProcessToDSL(process ProcessConfig, phases []Phase, vars map[string]string) string {
	var b strings.Builder
	for k, v := range vars {
		fmt.Fprintf(&b, "set %s: %q\n", k, v)
	}
	if len(vars) > 0 {
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "PROCESS %s:\n\n", process.Name)
	for _, step := range process.Steps {
		writeStepDSL(&b, step)
	}
	b.WriteString("END\n\n")
	for _, phase := range phases {
		writePhaseLineDSL(&b, phase)
	}
	return b.String()
}

func writeStepDSL(b *strings.Builder, step ProcessStep) {
	if step.WaitMs > 0 && step.Request.URL == "" {
		fmt.Fprintf(b, "wait %d\n\n", step.WaitMs)
		return
	}
	if step.Echo != "" && step.Request.URL == "" {
		fmt.Fprintf(b, "echo: %s\n\n", step.Echo)
		return
	}
	req := step.Request
	fmt.Fprintf(b, "%s %s\n", req.Method, req.URL)
	for _, h := range req.Headers {
		fmt.Fprintf(b, "  header %s: %s\n", h.Key, h.Value)
	}
	if req.Body != "" {
		fmt.Fprintf(b, "  body %s\n", req.Body)
	}
	if req.NoRedirect {
		b.WriteString("  no_redirect\n")
	}
	for _, a := range req.Assertions {
		fmt.Fprintf(b, "  assert %s %s %s\n", a.Source, a.Op, a.Value)
	}
	if req.ExpectedStatus > 0 {
		fmt.Fprintf(b, "  expect_status %d\n", req.ExpectedStatus)
	}
	if req.BodyContains != "" {
		fmt.Fprintf(b, "  expect_body %s\n", req.BodyContains)
	}
	b.WriteString("\n")
}

func writePhaseLineDSL(b *strings.Builder, phase Phase) {
	if phase.Distribution == DistRamp && phase.RPSEnd > 0 {
		fmt.Fprintf(b, "phase %d-%ds, rps:%d-%d, dist:ramp\n",
			phase.FromSecond, phase.ToSecond, phase.RPS, phase.RPSEnd)
		return
	}
	fmt.Fprintf(b, "phase %d-%ds, rps:%d, dist:%s\n",
		phase.FromSecond, phase.ToSecond, phase.RPS, phase.Distribution)
}

func BuildLoadTest(params MCPBuildParams) (MCPBuildResult, error) {
	if len(params.Curls) == 0 {
		return MCPBuildResult{}, fmt.Errorf("at least one curl command is required")
	}
	name := params.ProcessName
	if name == "" {
		name = "load_test"
	}
	dist := Distribution(params.Distribution)
	if dist == "" {
		dist = DistUniform
	}
	rps := params.RPS
	if rps <= 0 {
		rps = 1
	}
	duration := params.DurationSecs
	if duration <= 0 {
		duration = 10
	}
	phase := Phase{
		FromSecond:   0,
		ToSecond:     duration,
		RPS:          rps,
		RPSEnd:       params.RPSEnd,
		Distribution: dist,
	}
	process := CurlsToProcess(name, params.Curls, params.WaitBetween)
	script := ProcessToDSL(process, []Phase{phase}, params.Variables)
	summary := buildSummary(params, process)
	return MCPBuildResult{Script: script, Summary: summary}, nil
}

func buildSummary(params MCPBuildParams, process ProcessConfig) string {
	mode := params.Mode
	if mode == "" {
		mode = "sequential"
	}
	return fmt.Sprintf(
		"Generated %s load test '%s' with %d steps, %d RPS for %ds (%s distribution)",
		mode, process.Name, len(process.Steps), params.RPS, params.DurationSecs, params.Distribution,
	)
}

func GetMCPGuide() string {
	return mcpGuideText
}

func ListMCPTools() []MCPTool {
	return []MCPTool{
		{
			Name:        "guide",
			Description: "Get the Load Tester interactive guide. Start here to understand what you can do.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "parse_curls",
			Description: "Parse one or more curl commands into request configurations. Returns structured JSON with method, URL, headers, and body for each curl.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"curls": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Array of curl commands to parse"},
				},
				"required": []string{"curls"},
			},
		},
		{
			Name:        "build_load_test",
			Description: "Build a complete load test script (.lt) from curl commands. Supports sequential processes and parallel load modes.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"curls":           map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Array of curl commands"},
					"process_name":    map[string]any{"type": "string", "description": "Name for the process (e.g. 'create_order')"},
					"mode":            map[string]any{"type": "string", "enum": []string{"sequential", "parallel"}, "description": "sequential = run curls as ordered steps in a process. parallel = run as independent parallel requests"},
					"duration_secs":   map[string]any{"type": "integer", "description": "Test duration in seconds"},
					"rps":             map[string]any{"type": "integer", "description": "Requests per second"},
					"rps_end":         map[string]any{"type": "integer", "description": "End RPS for ramp distribution"},
					"distribution":    map[string]any{"type": "string", "enum": []string{"uniform", "random", "burst", "ramp"}, "description": "How to distribute requests within each second"},
					"wait_between_ms": map[string]any{"type": "integer", "description": "Milliseconds to wait between steps (sequential mode only)"},
					"variables":       map[string]any{"type": "object", "description": "Key-value pairs for DSL variables (e.g. {\"base\": \"https://api.example.com\"})"},
				},
				"required": []string{"curls"},
			},
		},
		{
			Name:        "explain_script",
			Description: "Explain what a .lt script will do without running it. Shows resolved variables, requests, phases, and assertions.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"script": map[string]any{"type": "string", "description": "The .lt script content to explain"},
				},
				"required": []string{"script"},
			},
		},
		{
			Name:        "validate_script",
			Description: "Validate a .lt script for syntax errors and configuration issues.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"script": map[string]any{"type": "string", "description": "The .lt script content to validate"},
				},
				"required": []string{"script"},
			},
		},
		{
			Name:        "build_request_script",
			Description: "Build a simple .lt script for a single HTTP request (no process). Useful for quick load tests on one endpoint.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"method":  map[string]any{"type": "string", "description": "HTTP method (GET, POST, PUT, DELETE, PATCH)"},
					"url":     map[string]any{"type": "string", "description": "Target URL"},
					"headers": map[string]any{"type": "object", "description": "Headers as key-value pairs"},
					"body":    map[string]any{"type": "string", "description": "Request body"},
					"phases":  map[string]any{"type": "array", "description": "Load phases array with from_sec, to_sec, rps, rps_end, distribution"},
				},
				"required": []string{"method", "url", "phases"},
			},
		},
		{
			Name:        "build_process_script",
			Description: "Build a .lt script with a PROCESS (sequential workflow). Add multiple steps (request/wait/echo), variables, assertions, CSV data, and phases.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":      map[string]any{"type": "string", "description": "Process name (e.g. 'order_flow')"},
					"steps":     map[string]any{"type": "array", "description": "Array of steps. Each: {type:'request'|'wait'|'echo', method, url, headers, body, assertions:[{source,op,value}], expect_status, no_redirect, wait_ms, message}"},
					"variables": map[string]any{"type": "object", "description": "Variables as key-value pairs (e.g. {\"base\": \"https://api.example.com\"})"},
					"csv_data":  map[string]any{"type": "string", "description": "Inline CSV data for data-driven testing"},
					"phases":    map[string]any{"type": "array", "description": "Load phases array"},
				},
				"required": []string{"name", "steps", "phases"},
			},
		},
		{
			Name:        "add_variables",
			Description: "Add variables to an existing .lt script. Replaces literal values with {variable} placeholders and adds 'set' declarations at the top.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"script":    map[string]any{"type": "string", "description": "The existing .lt script"},
					"variables": map[string]any{"type": "object", "description": "Variables to extract. Key = variable name, Value = literal text to replace (e.g. {\"base\": \"https://api.example.com\", \"token\": \"my-secret\"})"},
				},
				"required": []string{"script", "variables"},
			},
		},
		{
			Name:        "add_assertions",
			Description: "Add assertions to a specific step in a .lt script. Inserts assert lines after the matching request line.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"script":     map[string]any{"type": "string", "description": "The existing .lt script"},
					"step_line":  map[string]any{"type": "string", "description": "The request line to add assertions to (e.g. 'GET https://api.example.com/items')"},
					"assertions": map[string]any{"type": "array", "description": "Assertions to add. Each: {source: 'status'|'body'|'header:Name', op: 'eq'|'contains'|'not_contains', value: 'expected'}"},
				},
				"required": []string{"script", "step_line", "assertions"},
			},
		},
	}
}

func CallMCPTool(name string, argsJSON json.RawMessage) (string, error) {
	switch name {
	case "guide":
		return GetMCPGuide(), nil
	case "parse_curls":
		return callParseCurls(argsJSON)
	case "build_load_test":
		return callBuildLoadTest(argsJSON)
	case "explain_script":
		return callExplainScript(argsJSON)
	case "validate_script":
		return callValidateScript(argsJSON)
	case "build_request_script":
		return callBuildRequestScript(argsJSON)
	case "build_process_script":
		return callBuildProcessScript(argsJSON)
	case "add_variables":
		return callAddVariables(argsJSON)
	case "add_assertions":
		return callAddAssertions(argsJSON)
	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

func callParseCurls(argsJSON json.RawMessage) (string, error) {
	var args struct {
		Curls []string `json:"curls"`
	}
	if err := json.Unmarshal(argsJSON, &args); err != nil {
		return "", err
	}
	var results []RequestConfig
	for _, curl := range args.Curls {
		req, err := ParseCurl(curl)
		if err != nil {
			return "", fmt.Errorf("failed to parse curl: %w", err)
		}
		results = append(results, req)
	}
	out, _ := json.MarshalIndent(results, "", "  ")
	return string(out), nil
}

func callBuildLoadTest(argsJSON json.RawMessage) (string, error) {
	var params MCPBuildParams
	if err := json.Unmarshal(argsJSON, &params); err != nil {
		return "", err
	}
	result, err := BuildLoadTest(params)
	if err != nil {
		return "", err
	}
	out, _ := json.MarshalIndent(result, "", "  ")
	return string(out), nil
}

func callExplainScript(argsJSON json.RawMessage) (string, error) {
	var args struct {
		Script string `json:"script"`
	}
	if err := json.Unmarshal(argsJSON, &args); err != nil {
		return "", err
	}
	return ExplainDSL(args.Script), nil
}

func callValidateScript(argsJSON json.RawMessage) (string, error) {
	var args struct {
		Script string `json:"script"`
	}
	if err := json.Unmarshal(argsJSON, &args); err != nil {
		return "", err
	}
	config, err := CompileDSL(args.Script)
	if err != nil {
		return fmt.Sprintf("Compilation error: %v", err), nil
	}
	if err := ValidateTestConfig(config); err != nil {
		return fmt.Sprintf("Validation error: %v", err), nil
	}
	return "Script is valid. Ready to run.", nil
}

func callBuildRequestScript(argsJSON json.RawMessage) (string, error) {
	var params MCPRequestScriptParams
	if err := json.Unmarshal(argsJSON, &params); err != nil {
		return "", err
	}
	return BuildRequestScript(params), nil
}

func callBuildProcessScript(argsJSON json.RawMessage) (string, error) {
	var params MCPProcessScriptParams
	if err := json.Unmarshal(argsJSON, &params); err != nil {
		return "", err
	}
	return BuildProcessScript(params), nil
}

func callAddVariables(argsJSON json.RawMessage) (string, error) {
	var args struct {
		Script    string            `json:"script"`
		Variables map[string]string `json:"variables"`
	}
	if err := json.Unmarshal(argsJSON, &args); err != nil {
		return "", err
	}
	return AddVariablesToScript(args.Script, args.Variables), nil
}

func callAddAssertions(argsJSON json.RawMessage) (string, error) {
	var args struct {
		Script     string               `json:"script"`
		StepLine   string               `json:"step_line"`
		Assertions []MCPAssertionParams `json:"assertions"`
	}
	if err := json.Unmarshal(argsJSON, &args); err != nil {
		return "", err
	}
	return AddAssertionsToStep(args.Script, args.StepLine, args.Assertions), nil
}

// --- Granular script builders ---

type MCPPhaseParams struct {
	FromSec      int    `json:"from_sec"`
	ToSec        int    `json:"to_sec"`
	RPS          int    `json:"rps"`
	RPSEnd       int    `json:"rps_end,omitempty"`
	Distribution string `json:"distribution"`
}

type MCPAssertionParams struct {
	Source string `json:"source"`
	Op     string `json:"op"`
	Value  string `json:"value"`
}

type MCPRequestScriptParams struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
	Phases  []MCPPhaseParams  `json:"phases"`
}

type MCPStepParams struct {
	Type         string               `json:"type"`
	Method       string               `json:"method,omitempty"`
	URL          string               `json:"url,omitempty"`
	Headers      map[string]string    `json:"headers,omitempty"`
	Body         string               `json:"body,omitempty"`
	Assertions   []MCPAssertionParams `json:"assertions,omitempty"`
	ExpectStatus int                  `json:"expect_status,omitempty"`
	NoRedirect   bool                 `json:"no_redirect,omitempty"`
	WaitMs       int                  `json:"wait_ms,omitempty"`
	Message      string               `json:"message,omitempty"`
}

type MCPProcessScriptParams struct {
	Name      string            `json:"name"`
	Steps     []MCPStepParams   `json:"steps"`
	Variables map[string]string `json:"variables,omitempty"`
	CSVData   string            `json:"csv_data,omitempty"`
	Phases    []MCPPhaseParams  `json:"phases"`
}

func mcpPhasesToPhases(mp []MCPPhaseParams) []Phase {
	phases := make([]Phase, len(mp))
	for i, p := range mp {
		phases[i] = Phase{
			FromSecond:   p.FromSec,
			ToSecond:     p.ToSec,
			RPS:          p.RPS,
			RPSEnd:       p.RPSEnd,
			Distribution: Distribution(p.Distribution),
		}
	}
	return phases
}

func BuildRequestScript(params MCPRequestScriptParams) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", params.Method, params.URL)
	for k, v := range params.Headers {
		fmt.Fprintf(&b, "  header %s: %s\n", k, v)
	}
	if params.Body != "" {
		fmt.Fprintf(&b, "  body %s\n", params.Body)
	}
	b.WriteString("\n")
	for _, p := range mcpPhasesToPhases(params.Phases) {
		writePhaseLineDSL(&b, p)
	}
	return b.String()
}

func BuildProcessScript(params MCPProcessScriptParams) string {
	var b strings.Builder
	for k, v := range params.Variables {
		fmt.Fprintf(&b, "set %s: %q\n", k, v)
	}
	if len(params.Variables) > 0 {
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "PROCESS %s:\n\n", params.Name)
	for _, step := range params.Steps {
		writeMCPStep(&b, step)
	}
	b.WriteString("END\n\n")
	if params.CSVData != "" {
		b.WriteString("DATA csv:\n")
		b.WriteString(params.CSVData)
		if !strings.HasSuffix(params.CSVData, "\n") {
			b.WriteString("\n")
		}
		b.WriteString("END\n\n")
	}
	for _, p := range mcpPhasesToPhases(params.Phases) {
		writePhaseLineDSL(&b, p)
	}
	return b.String()
}

func writeMCPStep(b *strings.Builder, step MCPStepParams) {
	switch step.Type {
	case "wait":
		fmt.Fprintf(b, "wait %d\n\n", step.WaitMs)
	case "echo":
		fmt.Fprintf(b, "echo: %s\n\n", step.Message)
	default:
		method := step.Method
		if method == "" {
			method = "GET"
		}
		fmt.Fprintf(b, "%s %s\n", method, step.URL)
		for k, v := range step.Headers {
			fmt.Fprintf(b, "  header %s: %s\n", k, v)
		}
		if step.Body != "" {
			fmt.Fprintf(b, "  body %s\n", step.Body)
		}
		if step.NoRedirect {
			b.WriteString("  no_redirect\n")
		}
		for _, a := range step.Assertions {
			fmt.Fprintf(b, "  assert %s %s %s\n", a.Source, a.Op, a.Value)
		}
		if step.ExpectStatus > 0 {
			fmt.Fprintf(b, "  expect_status %d\n", step.ExpectStatus)
		}
		b.WriteString("\n")
	}
}

func AddVariablesToScript(script string, vars map[string]string) string {
	var header strings.Builder
	for k, v := range vars {
		fmt.Fprintf(&header, "set %s: %q\n", k, v)
	}
	header.WriteString("\n")
	replaced := script
	for k, v := range vars {
		replaced = strings.ReplaceAll(replaced, v, "{"+k+"}")
	}
	return header.String() + replaced
}

func AddAssertionsToStep(script, stepLine string, assertions []MCPAssertionParams) string {
	lines := strings.Split(script, "\n")
	var result []string
	for i, line := range lines {
		result = append(result, line)
		if strings.TrimSpace(line) == stepLine {
			insertIdx := i + 1
			for insertIdx < len(lines) && strings.HasPrefix(lines[insertIdx], "  ") {
				result = append(result, lines[insertIdx])
				insertIdx++
			}
			for _, a := range assertions {
				result = append(result, fmt.Sprintf("  assert %s %s %s", a.Source, a.Op, a.Value))
			}
			for j := insertIdx; j < len(lines); j++ {
				result = append(result, lines[j])
			}
			return strings.Join(result, "\n")
		}
	}
	return script
}

const mcpGuideText = `# Load Tester — AI Agent Guide

Welcome! You are connected to the Load Tester MCP. You help users create, configure, and run HTTP load tests.

## IMPORTANT: Start by showing this menu to the user

Ask the user:

"What would you like to do?

1. **Quick load test** — Paste a curl and I'll stress-test that endpoint (parallel load)
2. **API workflow test** — Chain multiple curls into a sequential process (POST → wait → GET → verify)
3. **Ramp-up test** — Gradually increase load from low to high RPS
4. **Data-driven test** — Run the same flow with different data from CSV
6. **Explain a script** — I'll break down what an existing .lt script does
7. **Validate a script** — Check for errors before running

Paste your curl commands or tell me about your API!"

## Workflow for each option

### Option 1: Quick load test (single endpoint)
1. Ask the user for the curl command
2. Use ` + "`parse_curls`" + ` to parse it
3. Ask: "How much load? (e.g., 10 RPS for 30 seconds, or ramp from 5 to 100)"
4. Use ` + "`build_request_script`" + ` with method, url, headers, body, and phases
5. Show the script, use ` + "`validate_script`" + ` to verify, then tell them how to run it

### Option 2: API workflow (sequential process)
1. Ask the user for their curl commands (in order)
2. Use ` + "`parse_curls`" + ` to parse all of them
3. Ask: "Should I add waits between steps? Any responses to verify?"
4. Use ` + "`build_process_script`" + ` with:
   - steps: each curl as a {type:"request", method, url, headers, body}
   - Add {type:"wait", wait_ms:2000} between steps if requested
   - Add {type:"echo", message:"..."} for logging between steps
5. Ask about assertions: "Should I check status codes? Body content?"
6. Use ` + "`add_assertions`" + ` to add assertions to specific steps
7. Ask: "Any common values I should extract as variables? (base URL, tokens, etc.)"
8. Use ` + "`add_variables`" + ` to replace literals with {variable} placeholders
9. Use ` + "`validate_script`" + ` and show the final script

### Option 3: Ramp-up test
1. Get the curl command
2. Ask: "Start RPS, end RPS, and duration?"
3. Use ` + "`build_request_script`" + ` with a ramp phase: {from_sec:0, to_sec:30, rps:5, rps_end:100, distribution:"ramp"}

### Option 4: Data-driven test
1. Get the curl command with placeholders like {name}, {email}
2. Ask for the CSV data
3. Use ` + "`build_process_script`" + ` with csv_data and variables

### Option 5-6: Explain/Validate
1. Ask the user to paste the script
2. Use ` + "`explain_script`" + ` or ` + "`validate_script`" + `

## Tool reference

### Granular builders (recommended for step-by-step construction)
- **build_request_script** — Build a simple .lt script for a single request. Params: method, url, headers, body, phases
- **build_process_script** — Build a process .lt script with full control. Params: name, steps, variables, csv_data, phases
- **add_variables** — Take an existing script and extract common values into variables. Params: script, variables (map of name→literal_value)
- **add_assertions** — Add assertions to a specific step. Params: script, step_line, assertions

### Quick builders
- **build_load_test** — One-shot: curls + config → complete script. Good for simple cases
- **parse_curls** — Parse curl commands into structured JSON (useful to inspect before building)

### Analysis
- **explain_script** — Dry-run: shows what each line does with resolved variables
- **validate_script** — Checks for compilation and validation errors

## DSL syntax reference (for when you need to edit scripts manually)

` + "```" + `
# Variables
set base: "https://api.example.com"
set token: "{env:API_TOKEN}"          # reads from environment

# Simple request
GET {base}/health
  header Authorization: Bearer {token}
  header Accept: application/json
  body {"key": "value"}
  expect_status 200

# Process (sequential steps under load)
PROCESS create_and_verify:

POST {base}/items
  header Content-Type: application/json
  body {"name": "test-{stamp}"}
  assert status eq 201

wait 2000

echo: verifying item was created...

GET {base}/items/latest
  assert status eq 200
  assert body contains test-
  assert header:Content-Type contains json

END

# CSV data for data-driven tests
DATA csv:
name,email
alice,alice@test.com
bob,bob@test.com
END

# Load phases
phase 0-10s, rps:5, dist:uniform        # steady 5 RPS
phase 10-30s, rps:5-100, dist:ramp      # ramp from 5 to 100
phase 30-40s, rps:200, dist:burst       # burst all 200 at once
phase 40-50s, rps:50, dist:random       # random timing

# Configuration
timeout 30s
think_time 200ms
connections 500

# CI thresholds (exit code 1 if violated)
assert p99 < 500ms
assert error_rate < 5.0
` + "```" + `

## Assertion operators
- ` + "`eq`" + ` — Exact match: ` + "`assert status eq 200`" + `
- ` + "`contains`" + ` — Substring: ` + "`assert body contains \"success\"`" + `
- ` + "`not_contains`" + ` — Must NOT contain: ` + "`assert header:Location not_contains legacy`" + `

## Assertion sources
- ` + "`status`" + ` — HTTP status code
- ` + "`body`" + ` — Response body text
- ` + "`header:Name`" + ` — Specific header value (e.g., header:Location, header:Content-Type)

## Running the test
Tell the user to run:
` + "```" + `
loadtester run -script test.lt -output report.html
` + "```" + `
Or open the Web UI: loadtester web (default port 8080)
Or load the .lt file in the Web UI's Script Editor or Process Editor tab.
`
