package main

import "net/http"

func (h *WebHandler) handleDocsPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(docsPageHTML))
}

const docsPageHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Load Tester - Documentation</title>
<style>
  * { margin: 0; padding: 0; box-sizing: border-box; }
  body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; background: #0f172a; color: #e2e8f0; line-height: 1.7; }
  .container { max-width: 900px; margin: 0 auto; padding: 32px 24px; }
  h1 { font-size: 32px; font-weight: 800; color: #f8fafc; margin-bottom: 8px; }
  .subtitle { color: #94a3b8; font-size: 15px; margin-bottom: 32px; }
  .subtitle a { color: #60a5fa; text-decoration: none; }
  .subtitle a:hover { text-decoration: underline; }
  h2 { font-size: 22px; font-weight: 700; color: #f1f5f9; margin: 36px 0 12px; padding-bottom: 6px; border-bottom: 1px solid #334155; }
  h3 { font-size: 16px; font-weight: 600; color: #cbd5e1; margin: 20px 0 8px; }
  p { margin-bottom: 12px; color: #cbd5e1; }
  code { background: #1e293b; padding: 2px 6px; border-radius: 4px; font-size: 13px; color: #7dd3fc; }
  pre { background: #1e293b; border: 1px solid #334155; border-radius: 8px; padding: 16px; margin: 12px 0 20px; overflow-x: auto; font-size: 13px; line-height: 1.6; color: #e2e8f0; }
  table { width: 100%%; border-collapse: collapse; margin: 12px 0 20px; }
  th, td { padding: 8px 12px; text-align: left; font-size: 13px; border-bottom: 1px solid #334155; }
  th { background: #1e293b; color: #94a3b8; font-weight: 600; text-transform: uppercase; font-size: 11px; letter-spacing: 0.04em; }
  td { color: #cbd5e1; }
  td code { font-size: 12px; }
  .nav { display: flex; gap: 12px; flex-wrap: wrap; margin-bottom: 32px; }
  .nav a { background: #1e293b; color: #60a5fa; padding: 6px 14px; border-radius: 6px; text-decoration: none; font-size: 13px; border: 1px solid #334155; }
  .nav a:hover { background: #334155; }
  .hint { background: #1e293b; border-left: 4px solid #3b82f6; padding: 12px 16px; border-radius: 0 8px 8px 0; margin: 12px 0; font-size: 14px; color: #94a3b8; }
  .hint strong { color: #60a5fa; }
</style>
</head>
<body>
<div class="container">
  <h1>Load Tester Documentation</h1>
  <div class="subtitle"><a href="/">Back to Web UI</a></div>

  <div class="nav">
    <a href="#quickstart">Quick Start</a>
    <a href="#cli">CLI Usage</a>
    <a href="#dsl">DSL Reference</a>
    <a href="#process">Process Mode</a>
    <a href="#assertions">Assertions</a>
    <a href="#data">Data-Driven</a>
    <a href="#multipart">Multipart</a>
    <a href="#examples">Examples</a>
    <a href="#mcp">MCP</a>
  </div>

  <h2 id="quickstart">Quick Start</h2>
  <p>Run without arguments to start the web UI:</p>
  <pre>./loadtester</pre>
  <p>This starts the web server on port 8080. Open <code>http://localhost:8080</code> for the interactive UI, or <code>http://localhost:8080/docs</code> for this page.</p>

  <h2 id="cli">CLI Usage</h2>
  <pre>./loadtester                             # start web UI (port 8080)
./loadtester web -port 9090              # start web UI on custom port
./loadtester run -script test.lt         # run a DSL script
./loadtester run -script test.lt -explain # dry-run: explain what the script does
./loadtester run -config test.json       # run from JSON config
./loadtester run -script test.lt -output report.html
./loadtester run -script test.lt -output report.json -format json</pre>

  <h2 id="dsl">DSL Reference</h2>
  <p>Scripts use the <code>.lt</code> extension. The DSL supports variables, HTTP requests, phases, and assertions.</p>

  <h3>Variables</h3>
  <pre>set base: "https://api.example.com"
set token: "{env:API_TOKEN}"      # reads from environment variable</pre>
  <p>Use <code>{variable_name}</code> anywhere in URLs, headers, or body. Special variable <code>{stamp}</code> generates a unique timestamp.</p>

  <h3>HTTP Requests</h3>
  <pre>GET {base}/health
  header Accept: application/json
  expect_status 200

POST {base}/items
  header Content-Type: application/json
  header Authorization: Bearer {token}
  body {"name": "test-item"}
  expect_status 201</pre>

  <h3>Phases</h3>
  <pre>phase 0-10s, rps:5, dist:uniform     # 5 RPS for 10 seconds
phase 10-30s, rps:10-100, dist:ramp   # ramp from 10 to 100 RPS
phase 30-40s, rps:200, dist:burst     # burst all 200 at second start
phase 40-50s, rps:50, dist:random     # random distribution within each second</pre>

  <table>
    <thead><tr><th>Distribution</th><th>Behavior</th></tr></thead>
    <tbody>
      <tr><td><code>uniform</code></td><td>Evenly spaced requests within each second</td></tr>
      <tr><td><code>random</code></td><td>Random offset within each second</td></tr>
      <tr><td><code>burst</code></td><td>All requests fire at the start of each second</td></tr>
      <tr><td><code>ramp</code></td><td>Linearly scales RPS from start to end value</td></tr>
    </tbody>
  </table>

  <h3>Global Settings</h3>
  <pre>timeout 30s
think_time 200ms
connections 500</pre>

  <h3>Thresholds (CI-friendly)</h3>
  <pre>assert p99 &lt; 500ms
assert error_rate &lt; 5.0</pre>
  <p>If thresholds are violated, the process exits with code 1.</p>

  <h2 id="process">Process Mode</h2>
  <p>A process defines a <strong>sequential workflow</strong> of HTTP steps executed as a single unit. Steps run in order; if any step fails, the process stops (fail-fast).</p>
  <pre>PROCESS create_and_verify:

POST {base}/items
  header Content-Type: application/json
  body {"name": "item-{stamp}"}
  expect_status 201

echo: item created, verifying...

wait 2000

GET {base}/items/latest
  assert status eq 200
  assert body contains item-

END

phase 0-10s, rps:1, dist:uniform</pre>

  <h3>Step Types</h3>
  <table>
    <thead><tr><th>Step</th><th>Syntax</th><th>Description</th></tr></thead>
    <tbody>
      <tr><td>HTTP request</td><td><code>GET/POST/PUT/DELETE url</code></td><td>Executes an HTTP request</td></tr>
      <tr><td>Wait</td><td><code>wait 5000</code> or <code>wait:5000</code></td><td>Pauses N milliseconds between steps</td></tr>
      <tr><td>Echo</td><td><code>echo: message</code></td><td>Logs a message (no HTTP call)</td></tr>
    </tbody>
  </table>

  <h2 id="assertions">Assertions</h2>
  <p>Assertions validate the response of each HTTP step inside a process.</p>
  <pre>GET {base}/resource
  no_redirect
  assert status eq 302
  assert header:Location contains cdn.example.com
  assert header:Location not_contains legacy.example.com
  assert body contains "success"</pre>

  <table>
    <thead><tr><th>Operator</th><th>Description</th><th>Example</th></tr></thead>
    <tbody>
      <tr><td><code>eq</code></td><td>Exact match</td><td><code>assert status eq 200</code></td></tr>
      <tr><td><code>contains</code></td><td>Substring match</td><td><code>assert body contains "ok"</code></td></tr>
      <tr><td><code>not_contains</code></td><td>Substring must NOT be present</td><td><code>assert header:Location not_contains legacy</code></td></tr>
    </tbody>
  </table>

  <h3>Assertion Sources</h3>
  <table>
    <thead><tr><th>Source</th><th>Description</th></tr></thead>
    <tbody>
      <tr><td><code>status</code></td><td>HTTP status code (as string)</td></tr>
      <tr><td><code>header:Name</code></td><td>Value of a response header</td></tr>
      <tr><td><code>body</code></td><td>Response body text</td></tr>
    </tbody>
  </table>

  <div class="hint"><strong>Reporting:</strong> When assertions fail, the HTML report shows an "Assertion Failures by Step" table and chart, indicating exactly which process step failed and why.</div>

  <h2 id="data">Data-Driven Tests</h2>
  <p>Provide CSV data inline. Each row feeds one iteration of the process. Headers become variable names.</p>
  <pre>PROCESS greet:
POST {base}/greet
  body {"name": "{name}", "role": "{role}"}
END

DATA csv:
name,role
alice,admin
bob,editor
charlie,viewer
END

phase 0-5s, rps:1, dist:uniform</pre>

  <h2 id="multipart">Multipart Uploads</h2>
  <p>Use <code>form_field</code> and <code>form_file</code> inside a request step to send multipart form data.</p>
  <pre>POST {base}/upload
  header Authorization: Bearer {token}
  form_field category: assets
  form_file document: ./sample.pdf
  expect_status 200</pre>

  <h3>No-Redirect Mode</h3>
  <p>Use <code>no_redirect</code> to prevent following HTTP redirects, allowing you to inspect 3xx responses.</p>
  <pre>GET {base}/resource
  no_redirect
  assert status eq 302
  assert header:Location contains expected-host.com</pre>

  <h2 id="examples">Full Examples</h2>

  <h3>Simple Load Test</h3>
  <pre># health_check.lt
set base: "https://httpbin.org"

GET {base}/get
  header Accept: application/json
  expect_status 200

phase 0-10s, rps:5, dist:uniform
timeout 30s
assert p99 &lt; 500ms
assert error_rate &lt; 5.0</pre>

  <h3>Sequential API Workflow</h3>
  <pre># api_process.lt
set base: "https://api.example.com"
set token: "{env:API_TOKEN}"

PROCESS create_and_verify:

POST {base}/items
  header Authorization: Bearer {token}
  header Content-Type: application/json
  body {"name": "test-{stamp}"}
  expect_status 201

wait 1000

GET {base}/items/latest
  header Authorization: Bearer {token}
  assert status eq 200

END

phase 0-5s, rps:1, dist:uniform</pre>

  <h3>Upload with Redirect Validation</h3>
  <pre># upload_flow.lt
set base: "https://api.example.com"

PROCESS upload_and_check:

POST {base}/files
  form_field category: images
  form_file photo: ./test.jpg
  expect_status 200

echo: upload complete, checking redirect...

GET {base}/files/latest
  no_redirect
  assert status eq 302
  assert header:Location contains cdn.example.com
  assert header:Location not_contains legacy.example.com

END

phase 0-3s, rps:1, dist:uniform</pre>

  <h3>Saving Scripts</h3>
  <p>Save your scripts as <code>.lt</code> files and run them from the CLI:</p>
  <pre>loadtester run -script my_flow.lt -output report.html</pre>
  <p>Or use the Web UI's <strong>Script Editor</strong> tab to write, save, and run scripts interactively.</p>

  <h2 id="mcp">MCP — AI Agent Integration</h2>
  <p>Load Tester includes a built-in <strong>MCP (Model Context Protocol) server</strong> that lets AI agents (Claude, Cursor, etc.) create and manage load tests through natural conversation.</p>

  <h3>How it works</h3>
  <p>Run the MCP server and connect your AI agent:</p>
  <pre>loadtester mcp</pre>
  <p>The server communicates via <strong>JSON-RPC over stdio</strong>, following the <a href="https://modelcontextprotocol.io" style="color:#60a5fa;">MCP specification</a>.</p>

  <h3>Configuration</h3>
  <p>Add this to your MCP client configuration (e.g. <code>claude_desktop_config.json</code> or <code>.cursor/mcp.json</code>):</p>
  <pre>{
  "mcpServers": {
    "loadtester": {
      "command": "./loadtester",
      "args": ["mcp"]
    }
  }
}</pre>

  <h3>What the agent can do</h3>
  <p>Once connected, the AI agent will:</p>
  <div class="hint"><strong>1.</strong> Ask you what you want to test (paste curls, describe your API, etc.)</div>
  <div class="hint"><strong>2.</strong> Parse your curl commands into structured requests</div>
  <div class="hint"><strong>3.</strong> Ask you about load configuration (RPS, duration, ramp-up, etc.)</div>
  <div class="hint"><strong>4.</strong> Generate a complete <code>.lt</code> script with variables, processes, and phases</div>
  <div class="hint"><strong>5.</strong> Explain and validate the script before running</div>

  <h3>Available MCP tools</h3>
  <table>
    <thead><tr><th>Tool</th><th>Description</th></tr></thead>
    <tbody>
      <tr><td><code>guide</code></td><td>Interactive guide that teaches the agent what it can do and how to help you</td></tr>
      <tr><td><code>parse_curls</code></td><td>Parse curl commands into structured request configs (method, URL, headers, body)</td></tr>
      <tr><td><code>build_load_test</code></td><td>Generate a complete <code>.lt</code> script from curls + load configuration</td></tr>
      <tr><td><code>explain_script</code></td><td>Dry-run: explain what a script does without executing it</td></tr>
      <tr><td><code>validate_script</code></td><td>Check a script for syntax errors and configuration issues</td></tr>
      <tr><td><code>build_request_script</code></td><td>Build a simple .lt script for a single request (no process)</td></tr>
      <tr><td><code>build_process_script</code></td><td>Build a process .lt script with steps, variables, assertions, CSV data</td></tr>
      <tr><td><code>add_variables</code></td><td>Inject variables into an existing script (replaces literals with placeholders)</td></tr>
      <tr><td><code>add_assertions</code></td><td>Add assertions to a specific step in a script</td></tr>
    </tbody>
  </table>

  <h3>Example conversation</h3>
  <pre><strong>You:</strong> I need to load test my API. Here are my curls:
  curl -X POST https://api.example.com/orders -H 'Content-Type: application/json' -d '{"item":"widget"}'
  curl https://api.example.com/orders/latest

<strong>Agent:</strong> I'll create a sequential process that:
  1. POSTs a new order
  2. GETs the latest order to verify

How much load? (RPS, duration, ramp-up?)

<strong>You:</strong> Start at 5 RPS, ramp to 50 over 30 seconds

<strong>Agent:</strong> Here's your script: [generates .lt file]
  - Process "order_flow" with 2 steps
  - Ramp phase: 5 RPS &rarr; 50 RPS over 30s
  - Run with: loadtester run -script order_flow.lt</pre>

  <h3>Modes</h3>
  <table>
    <thead><tr><th>Mode</th><th>Use case</th></tr></thead>
    <tbody>
      <tr><td><code>sequential</code></td><td>Curls become ordered steps in a PROCESS (create &rarr; wait &rarr; verify). Ideal for API workflows.</td></tr>
      <tr><td><code>parallel</code></td><td>Each curl fires independently at configured RPS. Ideal for stress testing single endpoints.</td></tr>
    </tbody>
  </table>

</div>
</body>
</html>`
