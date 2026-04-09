<div align="center">

# LoadTester

### Fast, visual HTTP load testing from your terminal

[![Go](https://img.shields.io/badge/Go-1.21+-00ADD8?style=for-the-badge&logo=go&logoColor=white)](https://go.dev)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg?style=for-the-badge)](LICENSE)
[![Buy Me A Coffee](https://img.shields.io/badge/Buy%20Me%20A%20Coffee-ffdd00?style=for-the-badge&logo=buy-me-a-coffee&logoColor=black)](https://buymeacoffee.com/seangulo)

**Configure. Fire. Analyze.** Zero dependencies. Single binary. Beautiful reports.

</div>

---

## Why LoadTester?

Most load testing tools are either too complex to set up or too simple to be useful. LoadTester gives you:

- **Web UI with live progress** — paste a cURL, configure phases, watch it run
- **DSL scripting** — write `.lt` scripts with variables, processes, assertions, and CSV data
- **MCP integration** — let AI agents build and run load tests via Model Context Protocol
- **Detailed error analysis** — categorized errors, sample bodies, full status code breakdown
- **Beautiful HTML reports** — self-contained, shareable, with interactive Chart.js graphs
- **Single binary** — no runtime, no containers, no config files needed

## Install

```bash
go install github.com/sergioangulo/loadtester@latest
```

Or build from source:

```bash
git clone https://github.com/sergioangulo/loadtest.git
cd loadtest
go build -o loadtester .
```

## Quick Start

### Web UI (recommended)

```bash
loadtester web -port 8080
```

Open `http://localhost:8080` — paste a cURL command or configure manually, add load phases, and click **Run Test**.

### CLI with DSL scripts

```bash
loadtester run -script test.lt -output report.html
open report.html
```

<details>
<summary><strong>Example .lt script</strong></summary>

```
set base: "https://api.example.com"
set token: "{env:API_TOKEN}"

PROCESS create_and_verify:

POST {base}/items
  header Authorization: Bearer {token}
  header Content-Type: application/json
  body {"name": "test-{stamp}"}
  assert status eq 201

wait 1000

GET {base}/items/latest
  assert status eq 200
  assert body contains test-

END

phase 0-10s, rps:5, dist:uniform
phase 10-30s, rps:5-50, dist:ramp
```

</details>

<details>
<summary><strong>Example JSON config</strong></summary>

```json
{
  "request": {
    "method": "POST",
    "url": "https://api.example.com/endpoint",
    "headers": [
      {"key": "Content-Type", "value": "application/json"}
    ],
    "body": "{\"key\":\"value\"}"
  },
  "phases": [
    {"from_second": 0, "to_second": 10, "rps": 5, "distribution": "uniform"},
    {"from_second": 10, "to_second": 20, "rps": 15, "distribution": "random"},
    {"from_second": 20, "to_second": 30, "rps": 30, "distribution": "burst"}
  ]
}
```

</details>

## Features

| Feature | Description |
|---|---|
| **cURL import** | Paste a cURL command and it auto-fills method, URL, headers, body |
| **DSL scripting** | Write `.lt` scripts with variables, processes, assertions, CSV data |
| **Load phases** | Define ramp-up / steady / ramp-down with per-phase RPS |
| **4 distribution modes** | `uniform`, `random`, `burst`, `ramp` |
| **Processes** | Chain multiple HTTP calls into sequential workflows under load |
| **Assertions** | Validate status codes, body content, and headers per step |
| **Data-driven testing** | Use inline CSV data to parameterize requests |
| **MCP server** | AI agents can build and run tests via Model Context Protocol |
| **Live progress** | Real-time progress bar + pending request counter via SSE |
| **Stop / Kill** | Cancel mid-test and still get a full report of what ran |
| **Error analysis** | Errors categorized as `timeout`, `connection_error`, `http_error` with sample bodies |
| **Multipart uploads** | Send files and form fields via `form_field` / `form_file` |
| **Save/load configs** | Save test configs and scripts on the server, reload them later |
| **Self-contained reports** | HTML reports with embedded Chart.js — share as a single file |
| **CI thresholds** | Set `assert p99 < 500ms` and `assert error_rate < 5.0` for pipeline gates |

## Report Contents

- **Summary cards** — total requests, errors, error rate, duration
- **Per-phase breakdown** — stats per load phase with independent metrics
- **Latency percentiles** — p50, p75, p90, p95, p99, min, max, avg, stddev
- **Charts** — latency scatter, phase latency bars, error rate bars, status code doughnut, percentile comparison
- **Per-second table** — requests, errors, error %, avg/min/max/p95 latency
- **Error analysis** — breakdown by category with sample messages and response bodies

## Cross-compile

Distribute a binary without requiring Go on the target machine:

```bash
# macOS Apple Silicon
GOOS=darwin GOARCH=arm64 go build -o loadtester-macos-arm64 .

# macOS Intel
GOOS=darwin GOARCH=amd64 go build -o loadtester-macos-amd64 .

# Linux
GOOS=linux GOARCH=amd64 go build -o loadtester-linux .

# Windows
GOOS=windows GOARCH=amd64 go build -o loadtester.exe .
```

## Running Tests

```bash
go test ./...
```

## Project Structure

| File | Description |
|---|---|
| `main.go` | CLI entry point |
| `config.go` | Types, parsing, validation |
| `executor.go` | HTTP request execution + error classification |
| `collector.go` | Thread-safe statistics aggregation |
| `runner.go` | Phase orchestrator with async execution |
| `report.go` | HTML report generation with Chart.js |
| `web.go` | Web UI + SSE streaming + REST API |
| `web_docs.go` | Built-in documentation page |
| `curlparser.go` | cURL command parser |
| `curl_export.go` | Export config as cURL command |
| `configstore.go` | Save/load config persistence |
| `scriptstore.go` | Save/load `.lt` script persistence |
| `dsl_compiler.go` | DSL compiler (`.lt` → `TestConfig`) |
| `dsl_parser.go` | DSL tokenizer and parser |
| `dsl_vars.go` | Variable resolution and template expansion |
| `dsl_data.go` | CSV data source parsing |
| `dsl_explain.go` | Dry-run script explainer |
| `process.go` | Process (sequential workflow) types |
| `assertion.go` | Response assertion logic |
| `datasource.go` | Data-driven test iteration |
| `threshold.go` | CI threshold evaluation |
| `templatevars.go` | Built-in template variables (`{stamp}`, etc.) |
| `mcp_server.go` | MCP (Model Context Protocol) server |
| `mcp_tools.go` | MCP tool definitions and handlers |

## License

[Apache 2.0](LICENSE) — free to use, modify, and distribute. Attribution required.

---

<div align="center">

**If this tool saved you time, consider buying me a coffee!**

[![Buy Me A Coffee](https://img.shields.io/badge/Buy%20Me%20A%20Coffee-ffdd00?style=for-the-badge&logo=buy-me-a-coffee&logoColor=black)](https://buymeacoffee.com/seangulo)

</div>
