package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

type WebHandler struct {
	mux          *http.ServeMux
	store        *ConfigStore
	scripts      *ScriptStore
	runnerMu     sync.Mutex
	activeRunner *Runner
}

func NewWebHandler(store *ConfigStore) *WebHandler {
	h := &WebHandler{mux: http.NewServeMux(), store: store, scripts: NewScriptStore(store.dir + "-scripts")}
	h.mux.HandleFunc("/", h.handleConfigPage)
	h.mux.HandleFunc("/api/run", h.handleRun)
	h.mux.HandleFunc("/api/parse-curl", h.handleParseCurl)
	h.mux.HandleFunc("/api/configs", h.handleListConfigs)
	h.mux.HandleFunc("/api/configs/save", h.handleSaveConfig)
	h.mux.HandleFunc("/api/configs/load", h.handleLoadConfig)
	h.mux.HandleFunc("/api/configs/delete", h.handleDeleteConfig)
	h.mux.HandleFunc("/api/stop", h.handleStop)
	h.mux.HandleFunc("/api/kill", h.handleKill)
	h.mux.HandleFunc("/api/run-script", h.handleRunScript)
	h.mux.HandleFunc("/api/run-process", h.handleRunProcess)
	h.mux.HandleFunc("/api/explain-script", h.handleExplainScript)
	h.mux.HandleFunc("/api/scripts", h.handleListScripts)
	h.mux.HandleFunc("/api/scripts/save", h.handleSaveScript)
	h.mux.HandleFunc("/api/scripts/load", h.handleLoadScript)
	h.mux.HandleFunc("/api/scripts/delete", h.handleDeleteScript)
	h.mux.HandleFunc("/api/generate-curl", h.handleGenerateCurl)
	h.mux.HandleFunc("/docs", h.handleDocsPage)
	return h
}

func (h *WebHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mux.ServeHTTP(w, r)
}

func (h *WebHandler) handleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to read body: %v", err), http.StatusBadRequest)
		return
	}

	config, err := ParseTestConfig(body)
	if err != nil {
		http.Error(w, fmt.Sprintf("invalid config: %v", err), http.StatusBadRequest)
		return
	}

	if err := ValidateTestConfig(config); err != nil {
		http.Error(w, fmt.Sprintf("validation error: %v", err), http.StatusBadRequest)
		return
	}

	if r.Header.Get("Accept") == "text/event-stream" {
		h.handleRunSSE(w, *config)
		return
	}

	h.handleRunPlain(w, *config)
}

func (h *WebHandler) handleRunPlain(w http.ResponseWriter, config TestConfig) {
	runner := NewRunner(config)
	runner.Run()

	reportData := BuildReportData(config, runner.Collector())
	html, err := RenderReportHTML(reportData)
	if err != nil {
		http.Error(w, fmt.Sprintf("report error: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(html))
}

func (h *WebHandler) handleStop(w http.ResponseWriter, r *http.Request) {
	h.runnerMu.Lock()
	runner := h.activeRunner
	h.runnerMu.Unlock()

	if runner == nil {
		http.Error(w, "no test running", http.StatusBadRequest)
		return
	}
	runner.Stop()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "stopped"})
}

func (h *WebHandler) handleKill(w http.ResponseWriter, r *http.Request) {
	h.runnerMu.Lock()
	runner := h.activeRunner
	h.runnerMu.Unlock()

	if runner == nil {
		http.Error(w, "no test running", http.StatusBadRequest)
		return
	}
	runner.Kill()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "killed"})
}

func (h *WebHandler) handleRunSSE(w http.ResponseWriter, config TestConfig) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	runner := NewRunner(config)

	h.runnerMu.Lock()
	h.activeRunner = runner
	h.runnerMu.Unlock()

	runner.OnProgress(func(e ProgressEvent) {
		progressJSON, _ := json.Marshal(e)
		fmt.Fprintf(w, "event: progress\ndata: %s\n\n", progressJSON)
		flusher.Flush()
	})

	runner.OnWaiting(func(e WaitingEvent) {
		waitingJSON, _ := json.Marshal(e)
		fmt.Fprintf(w, "event: waiting\ndata: %s\n\n", waitingJSON)
		flusher.Flush()
	})

	runner.Run()

	h.runnerMu.Lock()
	h.activeRunner = nil
	h.runnerMu.Unlock()

	reportData := BuildReportData(config, runner.Collector())
	html, err := RenderReportHTML(reportData)
	if err != nil {
		fmt.Fprintf(w, "event: error\ndata: %s\n\n", err.Error())
		flusher.Flush()
		return
	}

	writeSSEMultilineData(w, "report", html)
	flusher.Flush()
}

func writeSSEMultilineData(w io.Writer, event, content string) {
	fmt.Fprintf(w, "event: %s\n", event)
	for _, line := range strings.Split(content, "\n") {
		fmt.Fprintf(w, "data: %s\n", line)
	}
	fmt.Fprint(w, "\n")
}

func (h *WebHandler) handleRunProcess(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var payload struct {
		Process ProcessConfig `json:"process"`
		CSVData string        `json:"csv_data"`
		Phases  []Phase       `json:"phases"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON: %v", err), http.StatusBadRequest)
		return
	}
	config := TestConfig{
		Process: &payload.Process,
		Phases:  payload.Phases,
	}
	if payload.CSVData != "" {
		ds, err := NewDataSourceFromCSV(payload.CSVData)
		if err != nil {
			http.Error(w, fmt.Sprintf("CSV error: %v", err), http.StatusBadRequest)
			return
		}
		config.DataSource = ds
	}
	if err := ValidateTestConfig(&config); err != nil {
		http.Error(w, fmt.Sprintf("validation error: %v", err), http.StatusBadRequest)
		return
	}
	if r.Header.Get("Accept") == "text/event-stream" {
		h.handleRunSSE(w, config)
		return
	}
	h.handleRunPlain(w, config)
}

func (h *WebHandler) handleRunScript(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var payload struct {
		Script string `json:"script"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON: %v", err), http.StatusBadRequest)
		return
	}
	config, err := CompileDSL(payload.Script)
	if err != nil {
		http.Error(w, fmt.Sprintf("DSL compile error: %v", err), http.StatusBadRequest)
		return
	}
	if err := ValidateTestConfig(config); err != nil {
		http.Error(w, fmt.Sprintf("validation error: %v", err), http.StatusBadRequest)
		return
	}
	if r.Header.Get("Accept") == "text/event-stream" {
		h.handleRunSSE(w, *config)
		return
	}
	h.handleRunPlain(w, *config)
}

func (h *WebHandler) handleExplainScript(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var payload struct {
		Script string `json:"script"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON: %v", err), http.StatusBadRequest)
		return
	}
	result := ExplainDSL(payload.Script)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte(result))
}

func (h *WebHandler) handleSaveScript(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Name   string `json:"name"`
		Script string `json:"script"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON: %v", err), http.StatusBadRequest)
		return
	}
	if err := h.scripts.Save(payload.Name, payload.Script); err != nil {
		http.Error(w, fmt.Sprintf("save error: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "saved"})
}

func (h *WebHandler) handleLoadScript(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		http.Error(w, "name parameter required", http.StatusBadRequest)
		return
	}
	script, err := h.scripts.Load(name)
	if err != nil {
		http.Error(w, fmt.Sprintf("load error: %v", err), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"script": script})
}

func (h *WebHandler) handleListScripts(w http.ResponseWriter, r *http.Request) {
	names, err := h.scripts.List()
	if err != nil {
		http.Error(w, fmt.Sprintf("list error: %v", err), http.StatusInternalServerError)
		return
	}
	if names == nil {
		names = []string{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(names)
}

func (h *WebHandler) handleDeleteScript(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		http.Error(w, "name parameter required", http.StatusBadRequest)
		return
	}
	if err := h.scripts.Delete(name); err != nil {
		http.Error(w, fmt.Sprintf("delete error: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
}

func (h *WebHandler) handleParseCurl(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Curl string `json:"curl"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON: %v", err), http.StatusBadRequest)
		return
	}
	reqConfig, err := ParseCurl(payload.Curl)
	if err != nil {
		http.Error(w, fmt.Sprintf("curl parse error: %v", err), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reqConfig)
}

func (h *WebHandler) handleSaveConfig(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Name   string     `json:"name"`
		Config TestConfig `json:"config"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON: %v", err), http.StatusBadRequest)
		return
	}
	if err := h.store.Save(payload.Name, payload.Config); err != nil {
		http.Error(w, fmt.Sprintf("save error: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "saved"})
}

func (h *WebHandler) handleLoadConfig(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		http.Error(w, "name parameter required", http.StatusBadRequest)
		return
	}
	config, err := h.store.Load(name)
	if err != nil {
		http.Error(w, fmt.Sprintf("load error: %v", err), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(config)
}

func (h *WebHandler) handleListConfigs(w http.ResponseWriter, r *http.Request) {
	names, err := h.store.List()
	if err != nil {
		http.Error(w, fmt.Sprintf("list error: %v", err), http.StatusInternalServerError)
		return
	}
	if names == nil {
		names = []string{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(names)
}

func (h *WebHandler) handleDeleteConfig(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		http.Error(w, "name parameter required", http.StatusBadRequest)
		return
	}
	if err := h.store.Delete(name); err != nil {
		http.Error(w, fmt.Sprintf("delete error: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
}

func (h *WebHandler) handleGenerateCurl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	config, err := ParseTestConfig(body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	curl := BuildCurl(config.Request)
	w.Header().Set("Content-Type", "text/plain")
	fmt.Fprint(w, curl)
}

func (h *WebHandler) handleConfigPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	configJSON, _ := json.MarshalIndent(TestConfig{
		Request: RequestConfig{
			Method:  "POST",
			URL:     "https://example.com/api",
			Headers: []Header{{Key: "Content-Type", Value: "application/json"}},
			Body:    `{"key":"value"}`,
		},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 10, RPS: 5, Distribution: DistUniform},
		},
	}, "", "  ")

	w.Write([]byte(fmt.Sprintf(configPageTemplate, string(configJSON))))
}

const configPageTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Load Tester - Configuration</title>
<style>
  * { margin: 0; padding: 0; box-sizing: border-box; }
  body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; background: #0f172a; color: #e2e8f0; min-height: 100vh; }
  .container { max-width: 900px; margin: 0 auto; padding: 32px 24px; }
  h1 { font-size: 28px; font-weight: 700; color: #f8fafc; margin-bottom: 4px; }
  .subtitle { color: #94a3b8; font-size: 14px; margin-bottom: 32px; }
  h2 { font-size: 18px; font-weight: 600; color: #f1f5f9; margin: 24px 0 12px; }
  .form-group { margin-bottom: 16px; }
  label { display: block; font-size: 13px; font-weight: 600; color: #94a3b8; text-transform: uppercase; letter-spacing: 0.04em; margin-bottom: 6px; }
  input, select, textarea { width: 100%%; padding: 10px 14px; background: #1e293b; border: 1px solid #334155; border-radius: 8px; color: #f8fafc; font-size: 14px; font-family: inherit; }
  input:focus, select:focus, textarea:focus { outline: none; border-color: #3b82f6; box-shadow: 0 0 0 2px rgba(59,130,246,0.3); }
  textarea { font-family: 'SF Mono', Monaco, Consolas, monospace; font-size: 13px; resize: vertical; min-height: 80px; }
  .row { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; }
  .row3 { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 16px; }
  .phase-row { display: grid; grid-template-columns: 80px 80px 80px 80px 1fr 40px; gap: 8px; align-items: end; margin-bottom: 8px; }
  .phase-row input, .phase-row select { padding: 8px 10px; font-size: 13px; }
  .btn { padding: 10px 20px; border-radius: 8px; border: none; cursor: pointer; font-size: 14px; font-weight: 600; transition: all 0.15s; }
  .btn-primary { background: #3b82f6; color: white; }
  .btn-primary:hover { background: #2563eb; }
  .btn-primary:disabled { background: #475569; cursor: not-allowed; }
  .btn-sm { padding: 6px 12px; font-size: 12px; border-radius: 6px; }
  .btn-danger { background: #ef4444; color: white; }
  .btn-success { background: #22c55e; color: white; }
  .btn-success:hover { background: #16a34a; }
  .header-row { display: grid; grid-template-columns: 1fr 1fr 40px; gap: 8px; margin-bottom: 8px; }
  .header-row input { padding: 8px 10px; font-size: 13px; }
  .actions { display: flex; gap: 12px; margin-top: 32px; align-items: center; }
  .status { font-size: 14px; color: #94a3b8; }
  .status.running { color: #fbbf24; }
  .status.done { color: #4ade80; }
  .status.error { color: #f87171; }
  .json-editor { min-height: 300px; }
  .tabs { display: flex; gap: 0; margin-bottom: 24px; border-bottom: 1px solid #334155; }
  .tab { padding: 10px 20px; cursor: pointer; color: #94a3b8; font-size: 14px; font-weight: 500; border-bottom: 2px solid transparent; transition: all 0.15s; }
  .tab.active { color: #3b82f6; border-bottom-color: #3b82f6; }
  .tab:hover { color: #e2e8f0; }
  .tab-content { display: none; }
  .tab-content.active { display: block; }
  .hint { background: #1e293b; border-left: 4px solid #3b82f6; padding: 12px 16px; border-radius: 0 8px 8px 0; margin-bottom: 16px; font-size: 13px; color: #94a3b8; }
  .toolbar { display: flex; gap: 8px; flex-wrap: wrap; margin-bottom: 24px; padding: 16px; background: #1e293b; border-radius: 12px; border: 1px solid #334155; align-items: center; }
  .toolbar label { margin: 0; font-size: 12px; }
  .toolbar input, .toolbar select { width: auto; padding: 6px 10px; font-size: 13px; }
  .toolbar .btn { white-space: nowrap; }
  .config-name-input { width: 160px !important; }
  .curl-section { margin-bottom: 24px; }
  .curl-section textarea { min-height: 60px; }
  .saved-list { display: flex; gap: 6px; flex-wrap: wrap; margin-top: 8px; }
  .saved-chip { display: inline-flex; align-items: center; gap: 4px; background: #334155; color: #e2e8f0; padding: 4px 10px; border-radius: 6px; font-size: 12px; cursor: pointer; transition: all 0.15s; }
  .saved-chip:hover { background: #3b82f6; }
  .saved-chip .chip-delete { color: #94a3b8; margin-left: 4px; cursor: pointer; font-size: 14px; }
  .saved-chip .chip-delete:hover { color: #f87171; }
  .progress-container { display: none; margin-top: 16px; }
  .progress-container.active { display: block; }
  .progress-bar-outer { background: #1e293b; border-radius: 8px; height: 28px; overflow: hidden; border: 1px solid #334155; }
  .progress-bar-inner { background: linear-gradient(90deg, #3b82f6, #6366f1); height: 100%%; width: 0%%; transition: width 0.3s ease; display: flex; align-items: center; justify-content: center; font-size: 12px; font-weight: 600; color: white; min-width: 40px; }
  .progress-detail { font-size: 12px; color: #94a3b8; margin-top: 6px; }
  #report-frame { width: 100%%; border: none; border-radius: 12px; margin-top: 24px; background: white; display: none; min-height: 600px; }
  .script-editor { min-height: 400px; font-family: 'SF Mono', Monaco, Consolas, monospace; font-size: 13px; line-height: 1.5; tab-size: 2; }
  .explain-output { background: #0d1117; border: 1px solid #334155; border-radius: 8px; padding: 16px; font-family: 'SF Mono', Monaco, Consolas, monospace; font-size: 12px; color: #7ee787; white-space: pre-wrap; max-height: 300px; overflow-y: auto; margin-top: 12px; display: none; }
  .syntax-ref { background: #1e293b; border: 1px solid #334155; border-radius: 8px; margin-top: 16px; }
  .syntax-ref summary { padding: 12px 16px; cursor: pointer; font-size: 14px; font-weight: 600; color: #94a3b8; }
  .syntax-ref summary:hover { color: #e2e8f0; }
  .syntax-ref pre { padding: 0 16px 16px; font-size: 12px; color: #cbd5e1; line-height: 1.6; white-space: pre-wrap; }
  .script-toolbar { display: flex; gap: 8px; flex-wrap: wrap; margin-bottom: 12px; padding: 12px 16px; background: #1e293b; border-radius: 8px; border: 1px solid #334155; align-items: center; }
  .script-toolbar input { width: 160px; padding: 6px 10px; font-size: 13px; background: #0f172a; border: 1px solid #334155; border-radius: 6px; color: #f8fafc; }
</style>
</head>
<body>
<div class="container">
  <h1>&#9889; Load Tester</h1>
  <div class="subtitle">Configure your HTTP load test and generate a detailed report &mdash; <a href="/docs" style="color:#60a5fa;text-decoration:none;">Documentation</a></div>

  <div class="curl-section">
    <h2>Import from curl</h2>
    <div class="hint">Paste a curl command and it will auto-fill the request fields.</div>
    <div class="form-group">
      <textarea id="curl-input" placeholder="curl 'https://api.example.com/endpoint' -H 'Content-Type: application/json' --data-raw '{...}'"></textarea>
    </div>
    <button class="btn btn-sm btn-primary" onclick="importCurl()">Import curl</button>
    <label class="btn btn-sm btn-secondary" style="margin-left:4px;cursor:pointer">&#x1F4C2; From file<input type="file" id="curl-file-input" accept=".txt,.sh,.curl" onchange="importCurlFile(this)" style="display:none"></label>
    <span id="curl-status" class="status" style="margin-left:8px;font-size:12px"></span>
  </div>

  <div class="toolbar">
    <label>Saved Configs:</label>
    <input type="text" id="config-name" class="config-name-input" placeholder="config name">
    <button class="btn btn-sm btn-primary" onclick="saveConfig()">Save</button>
    <button class="btn btn-sm btn-success" onclick="refreshConfigList()">Refresh</button>
    <div id="saved-configs" class="saved-list"></div>
  </div>

  <div class="tabs">
    <div class="tab active" onclick="switchTab('visual')">Visual Editor</div>
    <div class="tab" onclick="switchTab('json')">JSON Editor</div>
    <div class="tab" onclick="switchTab('script')">Script Editor</div>
    <div class="tab" onclick="switchTab('process')">Process Editor</div>
  </div>

  <div id="tab-visual" class="tab-content active">
    <h2>Request</h2>
    <div class="row">
      <div class="form-group">
        <label>Method</label>
        <select id="method">
          <option value="GET">GET</option>
          <option value="POST" selected>POST</option>
          <option value="PUT">PUT</option>
          <option value="PATCH">PATCH</option>
          <option value="DELETE">DELETE</option>
        </select>
      </div>
      <div class="form-group">
        <label>URL</label>
        <input type="text" id="url" placeholder="https://api.example.com/endpoint">
      </div>
    </div>

    <h2>Headers</h2>
    <div class="hint">Add request headers as key-value pairs.</div>
    <div id="headers-container">
      <div class="header-row">
        <input type="text" placeholder="Key" value="Content-Type" class="header-key">
        <input type="text" placeholder="Value" value="application/json" class="header-value">
        <button class="btn btn-sm btn-danger" onclick="this.parentElement.remove()">&#x2715;</button>
      </div>
    </div>
    <button class="btn btn-sm btn-success" onclick="addHeader()">+ Header</button>

    <h2>Body</h2>
    <div class="form-group">
      <textarea id="body" placeholder='{"key":"value"}'></textarea>
    </div>

    <h2>Phases</h2>
    <div class="hint">Define load ramp phases. Each phase specifies: start/end second, requests per second (RPS), and Distribution pattern.</div>
    <div style="display:grid;grid-template-columns:80px 80px 80px 80px 1fr 40px;gap:8px;margin-bottom:4px;">
      <label style="font-size:11px">From (s)</label><label style="font-size:11px">To (s)</label><label style="font-size:11px">RPS</label><label style="font-size:11px">RPS End</label><label style="font-size:11px">Distribution</label><label></label>
    </div>
    <div id="phases-container">
      <div class="phase-row">
        <input type="number" value="0" min="0" class="phase-from">
        <input type="number" value="10" min="1" class="phase-to">
        <input type="number" value="5" min="1" class="phase-rps">
        <input type="number" value="" min="1" class="phase-rps-end" placeholder="-" title="RPS End (for ramp)">
        <select class="phase-dist" onchange="toggleRpsEnd(this)">
          <option value="uniform">uniform</option>
          <option value="random">random</option>
          <option value="burst">burst</option>
          <option value="ramp">ramp</option>
        </select>
        <button class="btn btn-sm btn-danger" onclick="this.parentElement.remove()">&#x2715;</button>
      </div>
    </div>
    <button class="btn btn-sm btn-success" onclick="addPhase()">+ Phase</button>
  </div>

  <div id="tab-json" class="tab-content">
    <div class="hint">Edit the full JSON configuration directly. Changes here override the visual editor.</div>
    <div class="form-group">
      <textarea id="json-editor" class="json-editor">%s</textarea>
    </div>
  </div>

  <div id="tab-script" class="tab-content">
    <div class="script-toolbar">
      <label>Scripts:</label>
      <input type="text" id="script-name" placeholder="script name">
      <button class="btn btn-sm btn-primary" onclick="saveScript()">Save</button>
      <button class="btn btn-sm btn-success" onclick="refreshScriptList()">Refresh</button>
      <div id="saved-scripts" class="saved-list"></div>
    </div>
    <div class="hint">Write your load test in DSL syntax. Use <strong>Explain</strong> to preview without running.</div>
    <div class="form-group">
      <textarea id="script-editor" class="script-editor" spellcheck="false" placeholder="# Example load test script
set base: &quot;https://api.example.com&quot;

GET {base}/health
  header Authorization: Bearer {env:TOKEN}
  expect_status 200

phase 0-10s, rps:5, dist:uniform
phase 10-30s, rps:5-50, dist:ramp

timeout 30s
think_time 200ms
connections 500

assert p99 < 200ms
assert error_rate < 5.0"></textarea>
    </div>
    <div style="display:flex;gap:8px;margin-top:8px;">
      <button class="btn btn-sm btn-primary" onclick="explainScript()">&#x1F50D; Explain</button>
      <button class="btn btn-sm btn-success" onclick="downloadScript()">&#x2913; Download .lt</button>
      <label class="btn btn-sm btn-secondary" style="cursor:pointer">&#x1F4C2; Import .lt<input type="file" accept=".lt,.txt" onchange="importScriptFile(this)" style="display:none"></label>
    </div>
    <div id="explain-output" class="explain-output"></div>
    <details class="syntax-ref">
      <summary>DSL Syntax Reference</summary>
      <pre>
# Variables
set name: "value"
set url: "https://" + "api.example.com"
set ts: {stamp}              # unix timestamp
set token: {env:API_TOKEN}   # env variable

# Requests (GET, POST, PUT, DELETE, PATCH)
GET {url}/endpoint
  header Content-Type: application/json
  header Authorization: Bearer {token}
  body {"key": "value-{{.RequestIndex}}"}
  expect_status 200
  expect_body "ok"

# Data blocks (parameterized requests)
DATA users:
  name, email
  "john", "john@test.com"
  "jane", "jane@test.com"
END

POST {url}/users
  body {"name": "{users.name}", "email": "{users.email}"}

# Scenarios (named groups)
SCENARIO health_check:
GET {url}/health

# Process (sequential steps under load)
PROCESS create_and_verify:
POST {url}/upload
  header x-token: {env:TOKEN}
  form_field category: assets
  form_file image: ./file.jpg
  expect_status 200
echo: waiting for propagation
wait:5000
GET {url}/resource
  no_redirect
  assert status eq 302
  assert header:Location contains andes_x
END

# Load phases
phase 0-10s, rps:5, dist:uniform
phase 10-30s, rps:5-100, dist:ramp

# Configuration
timeout 30s
think_time 200ms
connections 500

# CI thresholds
assert p99 &lt; 200ms
assert error_rate &lt; 5.0
      </pre>
    </details>
  </div>

  <div id="tab-process" class="tab-content">
    <div class="script-toolbar">
      <label>Saved Processes:</label>
      <input type="text" id="process-script-name" placeholder="process name">
      <button class="btn btn-sm btn-primary" onclick="saveProcessScript()">Save</button>
      <button class="btn btn-sm btn-success" onclick="refreshProcessScriptList()">Refresh</button>
      <label class="btn btn-sm btn-secondary" style="cursor:pointer">&#x1F4C2; Import .lt<input type="file" accept=".lt,.txt" onchange="importProcessFile(this)" style="display:none"></label>
      <div id="saved-process-scripts" class="saved-list"></div>
    </div>
    <div class="hint">Define a <strong>process</strong> (sequence of HTTP calls) and run it under load. Use <code>{variable}</code> placeholders and provide data via CSV.</div>
    <h3>Process Name</h3>
    <input type="text" id="process-name" class="config-name-input" placeholder="e.g. create_and_verify" style="margin-bottom:12px;">
    <h3>Steps</h3>
    <div class="hint">Each step is an HTTP request executed in order. Use variables like <code>{name}</code>, <code>{id}</code> that will be filled from CSV data.</div>
    <div id="process-steps">
    </div>
    <div style="display:flex;gap:8px;margin-top:8px;">
      <button class="btn btn-sm btn-success" onclick="addProcessStep('request')">+ HTTP Step</button>
      <button class="btn btn-sm btn-primary" onclick="addProcessStep('wait')">+ Wait</button>
      <button class="btn btn-sm btn-primary" onclick="addProcessStep('echo')">+ Echo</button>
    </div>

    <h3 style="margin-top:16px;">Data (CSV)</h3>
    <div class="hint">Provide variable values as CSV. Headers become variable names. Each row feeds one iteration.</div>
    <textarea id="process-csv" class="script-editor" rows="6" spellcheck="false" placeholder="name,email&#10;alice,alice@test.com&#10;bob,bob@test.com"></textarea>

    <h3 style="margin-top:16px;">Load Phases</h3>
    <div id="process-phases">
      <div class="phase-row">
        <input type="number" value="0" min="0" class="pphase-from">
        <input type="number" value="10" min="1" class="pphase-to">
        <input type="number" value="5" min="1" class="pphase-rps">
        <input type="number" value="" min="1" class="pphase-rps-end" placeholder="-" title="RPS End (for ramp)">
        <select class="pphase-dist" onchange="toggleRpsEnd(this)">
          <option value="uniform">uniform</option>
          <option value="random">random</option>
          <option value="burst">burst</option>
          <option value="ramp">ramp</option>
        </select>
        <button class="btn btn-sm btn-danger" onclick="this.parentElement.remove()">&#x2715;</button>
      </div>
    </div>
    <button class="btn btn-sm btn-success" onclick="addProcessPhase()">+ Phase</button>
    <div style="display:flex;gap:8px;margin-top:12px;">
      <button class="btn btn-primary" onclick="runProcess()">&#x25B6; Run Process</button>
      <button class="btn btn-sm btn-success" onclick="downloadProcessScript()">&#x2913; Download .lt</button>
    </div>
  </div>

  <div class="actions">
    <button id="run-btn" class="btn btn-primary" onclick="runTest()">&#x25B6; Run Test</button>
    <button id="stop-btn" class="btn btn-danger" onclick="stopTest()" style="display:none">&#x25A0; Stop</button>
    <button id="kill-btn" class="btn btn-sm" onclick="killTest()" style="display:none;background:#f59e0b;color:#0f172a;font-weight:700;">&#x26A0; Kill</button>
    <button id="download-report-btn" class="btn btn-sm btn-success" onclick="downloadReport()" style="display:none">&#x2913; Download Report</button>
    <button id="download-json-btn" class="btn btn-sm btn-primary" onclick="downloadJSON()">&#x2913; Download Config JSON</button>
    <button id="download-curl-btn" class="btn btn-sm btn-secondary" onclick="downloadCurl()">&#x2913; Download curl</button>
    <span id="status" class="status"></span>
  </div>

  <div id="progress-container" class="progress-container">
    <div class="progress-bar-outer">
      <div id="progress-bar" class="progress-bar-inner">0%%</div>
    </div>
    <div id="progress-detail" class="progress-detail"></div>
  </div>

  <iframe id="report-frame"></iframe>
</div>

<script>
function switchTab(name) {
  document.querySelectorAll('.tab').forEach(t => t.classList.remove('active'));
  document.querySelectorAll('.tab-content').forEach(t => t.classList.remove('active'));
  event.target.classList.add('active');
  document.getElementById('tab-' + name).classList.add('active');
  if (name === 'json') syncVisualToJSON();
}

function addHeader() {
  const c = document.getElementById('headers-container');
  const row = document.createElement('div');
  row.className = 'header-row';
  row.innerHTML = '<input type="text" placeholder="Key" class="header-key"><input type="text" placeholder="Value" class="header-value"><button class="btn btn-sm btn-danger" onclick="this.parentElement.remove()">&#x2715;</button>';
  c.appendChild(row);
}

function toggleRpsEnd(sel) {
  const row = sel.closest('.phase-row');
  const rpsEndInput = row.querySelector('.phase-rps-end') || row.querySelector('.pphase-rps-end');
  if (!rpsEndInput) return;
  if (sel.value === 'ramp') {
    rpsEndInput.style.opacity = '1';
    rpsEndInput.placeholder = 'End RPS';
    if (!rpsEndInput.value) rpsEndInput.value = parseInt(row.querySelector('.phase-rps,.pphase-rps').value) * 2 || 20;
  } else {
    rpsEndInput.style.opacity = '0.4';
    rpsEndInput.placeholder = '-';
    rpsEndInput.value = '';
  }
}

function addPhase() {
  const c = document.getElementById('phases-container');
  const rows = c.querySelectorAll('.phase-row');
  let lastTo = 10;
  if (rows.length > 0) {
    lastTo = parseInt(rows[rows.length-1].querySelector('.phase-to').value) || 10;
  }
  const row = document.createElement('div');
  row.className = 'phase-row';
  row.innerHTML = '<input type="number" value="' + lastTo + '" min="0" class="phase-from">' +
    '<input type="number" value="' + (lastTo+10) + '" min="1" class="phase-to">' +
    '<input type="number" value="10" min="1" class="phase-rps">' +
    '<input type="number" value="" min="1" class="phase-rps-end" placeholder="-" title="RPS End (for ramp)">' +
    '<select class="phase-dist" onchange="toggleRpsEnd(this)"><option value="uniform">uniform</option><option value="random">random</option><option value="burst">burst</option><option value="ramp">ramp</option></select>' +
    '<button class="btn btn-sm btn-danger" onclick="this.parentElement.remove()">&#x2715;</button>';
  c.appendChild(row);
}

function buildConfigFromVisual() {
  const headers = [];
  document.querySelectorAll('#headers-container .header-row').forEach(row => {
    const k = row.querySelector('.header-key').value.trim();
    const v = row.querySelector('.header-value').value.trim();
    if (k) headers.push({key: k, value: v});
  });
  const phases = [];
  document.querySelectorAll('#phases-container .phase-row').forEach(row => {
    const phase = {
      from_second: parseInt(row.querySelector('.phase-from').value) || 0,
      to_second: parseInt(row.querySelector('.phase-to').value) || 1,
      rps: parseInt(row.querySelector('.phase-rps').value) || 1,
      distribution: row.querySelector('.phase-dist').value
    };
    const rpsEnd = parseInt(row.querySelector('.phase-rps-end').value);
    if (rpsEnd > 0) phase.rps_end = rpsEnd;
    phases.push(phase);
  });
  return {
    request: {
      method: document.getElementById('method').value,
      url: document.getElementById('url').value,
      headers: headers,
      body: document.getElementById('body').value
    },
    phases: phases
  };
}

function syncVisualToJSON() {
  const config = buildConfigFromVisual();
  document.getElementById('json-editor').value = JSON.stringify(config, null, 2);
}

function getConfig() {
  const jsonTab = document.getElementById('tab-json');
  if (jsonTab.classList.contains('active')) {
    return JSON.parse(document.getElementById('json-editor').value);
  }
  return buildConfigFromVisual();
}

let lastReportHTML = '';

async function runTest() {
  const btn = document.getElementById('run-btn');
  const stopBtn = document.getElementById('stop-btn');
  const downloadReportBtn = document.getElementById('download-report-btn');
  const status = document.getElementById('status');
  const progressContainer = document.getElementById('progress-container');
  const progressBar = document.getElementById('progress-bar');
  const progressDetail = document.getElementById('progress-detail');
  const reportFrame = document.getElementById('report-frame');

  btn.disabled = true;
  stopBtn.style.display = 'inline-block';
  downloadReportBtn.style.display = 'none';
  status.className = 'status running';
  status.textContent = 'Starting load test...';
  progressContainer.className = 'progress-container active';
  progressBar.style.width = '0%%';
  progressBar.textContent = '0%%';
  progressDetail.textContent = '';
  reportFrame.style.display = 'none';
  lastReportHTML = '';

  try {
    const isProcess = document.getElementById('tab-process').classList.contains('active');
    if (isProcess) { runProcess(); return; }
    const isScript = document.getElementById('tab-script').classList.contains('active');
    const endpoint = isScript ? '/api/run-script' : '/api/run';
    const payload = isScript
      ? JSON.stringify({script: document.getElementById('script-editor').value})
      : JSON.stringify(getConfig());
    const resp = await fetch(endpoint, {
      method: 'POST',
      headers: {'Content-Type': 'application/json', 'Accept': 'text/event-stream'},
      body: payload
    });
    if (!resp.ok) throw new Error(await resp.text());

    const reader = resp.body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';
    let currentEvent = null;
    let dataChunks = [];

    while (true) {
      const {done, value} = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, {stream: true});

      const lines = buffer.split('\n');
      buffer = lines.pop();
      for (let i = 0; i < lines.length; i++) {
        const line = lines[i];
        if (line.startsWith('event: ')) {
          currentEvent = line.substring(7);
          dataChunks = [];
        } else if (line.startsWith('data: ')) {
          dataChunks.push(line.substring(6));
        } else if (line === '' && currentEvent) {
          const data = dataChunks.join('\n');
          if (currentEvent === 'progress') {
            const p = JSON.parse(data);
            const pct = p.total_seconds > 0 ? Math.round(((p.current_second + 1) / p.total_seconds) * 100) : 0;
            progressBar.style.width = pct + '%%';
            progressBar.textContent = pct + '%%';
            progressDetail.textContent = 'Second ' + (p.current_second + 1) + ' / ' + p.total_seconds + '  |  Phase ' + (p.phase_index + 1) + ' / ' + p.total_phases;
            status.textContent = 'Running... ' + pct + '%%';
          } else if (currentEvent === 'waiting') {
            const w = JSON.parse(data);
            if (w.pending > 0) {
              progressDetail.textContent = 'Waiting for ' + w.pending + ' of ' + w.total + ' requests to complete...';
              status.textContent = 'Waiting for pending responses... (' + w.pending + ' remaining)';
            } else {
              progressDetail.textContent = 'All requests completed.';
            }
          } else if (currentEvent === 'report') {
            lastReportHTML = data;
          } else if (currentEvent === 'error') {
            throw new Error(data);
          }
          currentEvent = null;
          dataChunks = [];
        }
      }
    }

    if (lastReportHTML) {
      progressBar.style.width = '100%%';
      progressBar.textContent = '100%%';
      status.className = 'status done';
      status.textContent = 'Done! Report displayed below.';
      reportFrame.style.display = 'block';
      reportFrame.srcdoc = lastReportHTML;
      downloadReportBtn.style.display = 'inline-block';
      reportFrame.scrollIntoView({behavior: 'smooth'});
    } else {
      throw new Error('No report received from server');
    }
  } catch (e) {
    status.className = 'status error';
    status.textContent = 'Error: ' + e.message;
    progressContainer.className = 'progress-container';
  } finally {
    btn.disabled = false;
    stopBtn.style.display = 'none';
    document.getElementById('kill-btn').style.display = 'none';
  }
}

async function stopTest() {
  const status = document.getElementById('status');
  status.textContent = 'Stopping (finishing pending requests)...';
  document.getElementById('kill-btn').style.display = 'inline-block';
  await fetch('/api/stop', {method: 'POST'});
}

async function killTest() {
  const status = document.getElementById('status');
  status.textContent = 'Killing — discarding pending requests...';
  document.getElementById('kill-btn').style.display = 'none';
  await fetch('/api/kill', {method: 'POST'});
}

function downloadReport() {
  if (!lastReportHTML) return;
  const blob = new Blob([lastReportHTML], {type: 'text/html'});
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = 'loadtest-report-' + new Date().toISOString().slice(0,19).replace(/[:]/g,'-') + '.html';
  a.click();
  URL.revokeObjectURL(url);
}

function downloadJSON() {
  const config = getConfig();
  const blob = new Blob([JSON.stringify(config, null, 2)], {type: 'application/json'});
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = 'loadtest-config-' + new Date().toISOString().slice(0,19).replace(/[:]/g,'-') + '.json';
  a.click();
  URL.revokeObjectURL(url);
}

async function downloadCurl() {
  const config = getConfig();
  try {
    const resp = await fetch('/api/generate-curl', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify(config)
    });
    if (!resp.ok) throw new Error(await resp.text());
    const curl = await resp.text();
    const blob = new Blob([curl], {type: 'text/plain'});
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'curl-command-' + new Date().toISOString().slice(0,19).replace(/[:]/g,'-') + '.txt';
    a.click();
    URL.revokeObjectURL(url);
  } catch(e) {
    alert('Error generating curl: ' + e.message);
  }
}

async function importCurl() {
  const curlInput = document.getElementById('curl-input').value.trim();
  const curlStatus = document.getElementById('curl-status');
  if (!curlInput) { curlStatus.textContent = 'Paste a curl command first'; curlStatus.className = 'status error'; return; }
  curlStatus.className = 'status running'; curlStatus.textContent = 'Parsing...';
  try {
    const resp = await fetch('/api/parse-curl', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({curl: curlInput}) });
    if (!resp.ok) throw new Error(await resp.text());
    const req = await resp.json();
    document.getElementById('method').value = req.method || 'GET';
    document.getElementById('url').value = req.url || '';
    document.getElementById('body').value = req.body || '';
    const hc = document.getElementById('headers-container');
    hc.innerHTML = '';
    (req.headers || []).forEach(h => { const row = document.createElement('div'); row.className = 'header-row'; row.innerHTML = '<input type="text" placeholder="Key" value="'+h.key+'" class="header-key"><input type="text" placeholder="Value" value="'+h.value.replace(/"/g,'&quot;')+'" class="header-value"><button class="btn btn-sm btn-danger" onclick="this.parentElement.remove()">&#x2715;</button>'; hc.appendChild(row); });
    curlStatus.className = 'status done'; curlStatus.textContent = 'Imported!';
  } catch(e) { curlStatus.className = 'status error'; curlStatus.textContent = 'Error: ' + e.message; }
}

function importCurlFile(input) {
  const file = input.files[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = function(e) {
    document.getElementById('curl-input').value = e.target.result.trim();
    input.value = '';
    importCurl();
  };
  reader.readAsText(file);
}

async function saveConfig() {
  const name = document.getElementById('config-name').value.trim();
  if (!name) { alert('Enter a config name'); return; }
  const config = getConfig();
  const resp = await fetch('/api/configs/save', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({name: name, config: config}) });
  if (resp.ok) { refreshConfigList(); } else { alert('Save failed: ' + await resp.text()); }
}

async function loadConfig(name) {
  const resp = await fetch('/api/configs/load?name=' + encodeURIComponent(name));
  if (!resp.ok) { alert('Load failed: ' + await resp.text()); return; }
  const config = await resp.json();
  document.getElementById('method').value = config.request.method || 'GET';
  document.getElementById('url').value = config.request.url || '';
  document.getElementById('body').value = config.request.body || '';
  const hc = document.getElementById('headers-container');
  hc.innerHTML = '';
  (config.request.headers || []).forEach(h => { const row = document.createElement('div'); row.className = 'header-row'; row.innerHTML = '<input type="text" placeholder="Key" value="'+h.key+'" class="header-key"><input type="text" placeholder="Value" value="'+h.value.replace(/"/g,'&quot;')+'" class="header-value"><button class="btn btn-sm btn-danger" onclick="this.parentElement.remove()">&#x2715;</button>'; hc.appendChild(row); });
  const pc = document.getElementById('phases-container');
  pc.innerHTML = '';
  (config.phases || []).forEach(p => { const row = document.createElement('div'); row.className = 'phase-row'; row.innerHTML = '<input type="number" value="'+p.from_second+'" min="0" class="phase-from"><input type="number" value="'+p.to_second+'" min="1" class="phase-to"><input type="number" value="'+p.rps+'" min="1" class="phase-rps"><input type="number" value="'+(p.rps_end||'')+'" min="1" class="phase-rps-end" placeholder="-" title="RPS End (for ramp)"><select class="phase-dist" onchange="toggleRpsEnd(this)"><option value="uniform"'+(p.distribution==='uniform'?' selected':'')+'>uniform</option><option value="random"'+(p.distribution==='random'?' selected':'')+'>random</option><option value="burst"'+(p.distribution==='burst'?' selected':'')+'>burst</option><option value="ramp"'+(p.distribution==='ramp'?' selected':'')+'>ramp</option></select><button class="btn btn-sm btn-danger" onclick="this.parentElement.remove()">&#x2715;</button>'; pc.appendChild(row); });
  document.getElementById('config-name').value = name;
}

async function deleteConfig(name, ev) {
  ev.stopPropagation();
  if (!confirm('Delete config "' + name + '"?')) return;
  await fetch('/api/configs/delete?name=' + encodeURIComponent(name), { method: 'DELETE' });
  refreshConfigList();
}

async function refreshConfigList() {
  const resp = await fetch('/api/configs');
  const names = await resp.json();
  const container = document.getElementById('saved-configs');
  container.innerHTML = '';
  names.forEach(n => { const chip = document.createElement('span'); chip.className = 'saved-chip'; chip.onclick = () => loadConfig(n); chip.innerHTML = n + ' <span class="chip-delete" onclick="deleteConfig(\''+n+'\', event)">&#x2715;</span>'; container.appendChild(chip); });
}

async function explainScript() {
  const script = document.getElementById('script-editor').value;
  const output = document.getElementById('explain-output');
  if (!script.trim()) { output.style.display = 'block'; output.textContent = 'Write a script first.'; return; }
  try {
    const resp = await fetch('/api/explain-script', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({script: script}) });
    if (!resp.ok) throw new Error(await resp.text());
    output.textContent = await resp.text();
    output.style.display = 'block';
  } catch(e) { output.textContent = 'Error: ' + e.message; output.style.display = 'block'; }
}

function downloadScript() {
  const script = document.getElementById('script-editor').value;
  const name = document.getElementById('script-name').value.trim() || 'loadtest';
  const blob = new Blob([script], {type: 'text/plain'});
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name + '.lt';
  a.click();
  URL.revokeObjectURL(url);
}

async function saveScript() {
  const name = document.getElementById('script-name').value.trim();
  if (!name) { alert('Enter a script name'); return; }
  const script = document.getElementById('script-editor').value;
  const resp = await fetch('/api/scripts/save', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({name: name, script: script}) });
  if (resp.ok) { refreshScriptList(); } else { alert('Save failed: ' + await resp.text()); }
}

async function loadScript(name) {
  const resp = await fetch('/api/scripts/load?name=' + encodeURIComponent(name));
  if (!resp.ok) { alert('Load failed: ' + await resp.text()); return; }
  const data = await resp.json();
  document.getElementById('script-editor').value = data.script;
  document.getElementById('script-name').value = name;
}

async function deleteScript(name, ev) {
  ev.stopPropagation();
  if (!confirm('Delete script "' + name + '"?')) return;
  await fetch('/api/scripts/delete?name=' + encodeURIComponent(name), { method: 'DELETE' });
  refreshScriptList();
}

async function refreshScriptList() {
  const resp = await fetch('/api/scripts');
  const names = await resp.json();
  const container = document.getElementById('saved-scripts');
  container.innerHTML = '';
  names.forEach(n => { const chip = document.createElement('span'); chip.className = 'saved-chip'; chip.onclick = () => loadScript(n); chip.innerHTML = n + ' <span class="chip-delete" onclick="deleteScript(\''+n+'\', event)">&#x2715;</span>'; container.appendChild(chip); });
}

function addProcessStep(type) {
  const c = document.getElementById('process-steps');
  const row = document.createElement('div');
  row.dataset.stepType = type;
  row.style = 'background:#1e293b;border:1px solid #334155;border-radius:8px;padding:12px;margin-bottom:8px;position:relative;';
  const removeBtn = '<button class="btn btn-sm btn-danger" style="position:absolute;top:8px;right:8px;" onclick="this.parentElement.remove()">&#x2715;</button>';
  if (type === 'wait') {
    row.innerHTML = removeBtn + '<div style="display:flex;align-items:center;gap:12px;"><span style="color:#fbbf24;font-weight:600;">&#x23F1; Wait</span><input type="number" class="step-wait-ms" value="5000" min="0" style="width:120px;" placeholder="ms"><span style="color:#94a3b8;font-size:12px;">milliseconds</span></div>';
  } else if (type === 'echo') {
    row.innerHTML = removeBtn + '<div style="display:flex;align-items:center;gap:12px;"><span style="color:#a78bfa;font-weight:600;">&#x1F4AC; Echo</span><input type="text" class="step-echo" style="flex:1;" placeholder="message to log"></div>';
  } else {
    row.innerHTML = removeBtn + requestStepHTML();
  }
  c.appendChild(row);
}

function requestStepHTML() {
  return '<div class="row"><div class="form-group"><label>Method</label><select class="step-method"><option value="GET">GET</option><option value="POST">POST</option><option value="PUT">PUT</option><option value="DELETE">DELETE</option><option value="PATCH">PATCH</option></select></div><div class="form-group" style="flex:3"><label>URL</label><input type="text" class="step-url" placeholder="https://api.example.com/{id}"></div></div>' +
    '<div class="form-group"><label>Headers <small>(Key: Value, one per line)</small></label><textarea class="step-headers" rows="2" placeholder="Content-Type: application/json"></textarea></div>' +
    '<div class="form-group"><label>Body</label><textarea class="step-body" rows="2"></textarea></div>' +
    '<div style="display:flex;gap:16px;flex-wrap:wrap;align-items:center;margin:8px 0;">' +
      '<label style="display:flex;align-items:center;gap:6px;margin:0;cursor:pointer;"><input type="checkbox" class="step-no-redirect"> No Redirect</label>' +
    '</div>' +
    '<details style="margin:8px 0;"><summary style="cursor:pointer;font-size:13px;color:#94a3b8;font-weight:600;">Assertions</summary>' +
      '<div class="step-assertions" style="margin-top:8px;"></div>' +
      '<button class="btn btn-sm btn-success" style="margin-top:4px;" onclick="addAssertion(this)">+ Assertion</button>' +
    '</details>' +
    '<details style="margin:8px 0;"><summary style="cursor:pointer;font-size:13px;color:#94a3b8;font-weight:600;">Multipart Form Data</summary>' +
      '<div style="margin-top:8px;"><label style="font-size:12px;">Form Fields <small>(name: value, one per line)</small></label><textarea class="step-form-fields" rows="2" placeholder="category: assets"></textarea></div>' +
      '<div style="margin-top:8px;"><label style="font-size:12px;">Form Files <small>(field_name: file_path, one per line)</small></label><textarea class="step-form-files" rows="2" placeholder="image: ./file.jpg"></textarea></div>' +
    '</details>' +
    '<div class="row" style="margin-top:8px;">' +
      '<div class="form-group"><label>Expected Status</label><input type="number" class="step-expect-status" placeholder="200"></div>' +
      '<div class="form-group"><label>Body Contains</label><input type="text" class="step-expect-body" placeholder="optional"></div>' +
    '</div>';
}

function addAssertion(btn) {
  const container = btn.previousElementSibling;
  const row = document.createElement('div');
  row.style = 'display:flex;gap:8px;margin-bottom:4px;align-items:center;';
  row.innerHTML = '<select class="assert-source" style="width:160px;padding:6px;font-size:12px;"><option value="status">status</option><option value="header:Location">header:Location</option><option value="header:Content-Type">header:Content-Type</option><option value="body">body</option></select>' +
    '<select class="assert-op" style="width:120px;padding:6px;font-size:12px;"><option value="eq">eq</option><option value="contains">contains</option><option value="not_contains">not_contains</option></select>' +
    '<input type="text" class="assert-value" placeholder="value" style="flex:1;padding:6px;font-size:12px;">' +
    '<button class="btn btn-sm btn-danger" onclick="this.parentElement.remove()" style="padding:4px 8px;">&#x2715;</button>';
  container.appendChild(row);
}

function addProcessPhase() {
  const c = document.getElementById('process-phases');
  const rows = c.querySelectorAll('.phase-row');
  let lastTo = 10;
  if (rows.length > 0) lastTo = parseInt(rows[rows.length-1].querySelector('.pphase-to').value) || 10;
  const row = document.createElement('div');
  row.className = 'phase-row';
  row.innerHTML = '<input type="number" value="' + lastTo + '" min="0" class="pphase-from">' +
    '<input type="number" value="' + (lastTo+10) + '" min="1" class="pphase-to">' +
    '<input type="number" value="10" min="1" class="pphase-rps">' +
    '<input type="number" value="" min="1" class="pphase-rps-end" placeholder="-" title="RPS End (for ramp)">' +
    '<select class="pphase-dist" onchange="toggleRpsEnd(this)"><option value="uniform">uniform</option><option value="random">random</option><option value="burst">burst</option><option value="ramp">ramp</option></select>' +
    '<button class="btn btn-sm btn-danger" onclick="this.parentElement.remove()">&#x2715;</button>';
  c.appendChild(row);
}

function buildProcessPayload() {
  const steps = [];
  document.querySelectorAll('#process-steps > div').forEach(row => {
    const type = row.dataset.stepType;
    if (type === 'wait') {
      steps.push({wait_ms: parseInt(row.querySelector('.step-wait-ms').value) || 0});
    } else if (type === 'echo') {
      steps.push({echo: row.querySelector('.step-echo').value});
    } else {
      steps.push({request: buildRequestFromRow(row)});
    }
  });
  const phases = [];
  document.querySelectorAll('#process-phases .phase-row').forEach(row => {
    const phase = {
      from_second: parseInt(row.querySelector('.pphase-from').value) || 0,
      to_second: parseInt(row.querySelector('.pphase-to').value) || 1,
      rps: parseInt(row.querySelector('.pphase-rps').value) || 1,
      distribution: row.querySelector('.pphase-dist').value
    };
    const rpsEnd = parseInt(row.querySelector('.pphase-rps-end').value);
    if (rpsEnd > 0) phase.rps_end = rpsEnd;
    phases.push(phase);
  });
  return {
    process: { name: document.getElementById('process-name').value || 'unnamed', steps: steps },
    csv_data: document.getElementById('process-csv').value,
    phases: phases
  };
}

function parseKeyValueLines(text) {
  const result = [];
  if (!text || !text.trim()) return result;
  text.trim().split('\n').forEach(line => {
    const idx = line.indexOf(':');
    if (idx > 0) result.push({key: line.slice(0,idx).trim(), value: line.slice(idx+1).trim()});
  });
  return result;
}

function buildRequestFromRow(row) {
  const headers = parseKeyValueLines(row.querySelector('.step-headers').value);
  const assertions = [];
  row.querySelectorAll('.step-assertions > div').forEach(aRow => {
    assertions.push({
      source: aRow.querySelector('.assert-source').value,
      op: aRow.querySelector('.assert-op').value,
      value: aRow.querySelector('.assert-value').value
    });
  });
  const formFields = [];
  const ffText = (row.querySelector('.step-form-fields') || {}).value || '';
  if (ffText.trim()) ffText.trim().split('\n').forEach(line => {
    const idx = line.indexOf(':');
    if (idx > 0) formFields.push({name: line.slice(0,idx).trim(), value: line.slice(idx+1).trim()});
  });
  const formFiles = [];
  const fileText = (row.querySelector('.step-form-files') || {}).value || '';
  if (fileText.trim()) fileText.trim().split('\n').forEach(line => {
    const idx = line.indexOf(':');
    if (idx > 0) formFiles.push({field_name: line.slice(0,idx).trim(), file_path: line.slice(idx+1).trim()});
  });
  const noRedirect = row.querySelector('.step-no-redirect') ? row.querySelector('.step-no-redirect').checked : false;
  const req = {
    method: row.querySelector('.step-method').value,
    url: row.querySelector('.step-url').value,
    headers: headers,
    body: row.querySelector('.step-body').value,
    expected_status: parseInt(row.querySelector('.step-expect-status').value) || 0,
    body_contains: row.querySelector('.step-expect-body').value
  };
  if (noRedirect) req.no_redirect = true;
  if (assertions.length > 0) req.assertions = assertions;
  if (formFields.length > 0) req.form_fields = formFields;
  if (formFiles.length > 0) req.form_files = formFiles;
  return req;
}

async function runProcess() {
  const btn = document.getElementById('run-btn');
  const stopBtn = document.getElementById('stop-btn');
  const downloadReportBtn = document.getElementById('download-report-btn');
  const status = document.getElementById('status');
  const progressContainer = document.getElementById('progress-container');
  const progressBar = document.getElementById('progress-bar');
  const progressDetail = document.getElementById('progress-detail');
  const reportFrame = document.getElementById('report-frame');

  btn.disabled = true;
  stopBtn.style.display = 'inline-block';
  downloadReportBtn.style.display = 'none';
  status.className = 'status running';
  status.textContent = 'Starting process load test...';
  progressContainer.className = 'progress-container active';
  progressBar.style.width = '0%%';
  progressBar.textContent = '0%%';
  progressDetail.textContent = '';
  reportFrame.style.display = 'none';
  lastReportHTML = '';

  try {
    const payload = buildProcessPayload();
    const resp = await fetch('/api/run-process', {
      method: 'POST',
      headers: {'Content-Type': 'application/json', 'Accept': 'text/event-stream'},
      body: JSON.stringify(payload)
    });
    if (!resp.ok) throw new Error(await resp.text());

    const reader = resp.body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';
    let currentEvent = null;
    let dataChunks = [];

    while (true) {
      const {done, value} = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, {stream: true});
      const lines = buffer.split('\n');
      buffer = lines.pop();
      for (let i = 0; i < lines.length; i++) {
        const line = lines[i];
        if (line.startsWith('event: ')) { currentEvent = line.substring(7); dataChunks = []; }
        else if (line.startsWith('data: ')) { dataChunks.push(line.substring(6)); }
        else if (line === '' && currentEvent) {
          const data = dataChunks.join('\n');
          if (currentEvent === 'progress') {
            const p = JSON.parse(data);
            const pct = p.total_seconds > 0 ? Math.round(((p.current_second + 1) / p.total_seconds) * 100) : 0;
            progressBar.style.width = pct + '%%';
            progressBar.textContent = pct + '%%';
            progressDetail.textContent = 'Second ' + (p.current_second+1) + '/' + p.total_seconds;
            status.textContent = 'Running... ' + pct + '%%';
          } else if (currentEvent === 'waiting') {
            const w = JSON.parse(data);
            progressDetail.textContent = w.pending > 0 ? 'Waiting for ' + w.pending + ' requests...' : 'All done.';
          } else if (currentEvent === 'report') { lastReportHTML = data; }
          else if (currentEvent === 'error') { throw new Error(data); }
          currentEvent = null; dataChunks = [];
        }
      }
    }
    if (lastReportHTML) {
      progressBar.style.width = '100%%';
      progressBar.textContent = '100%%';
      status.className = 'status done';
      status.textContent = 'Done! Report below.';
      reportFrame.style.display = 'block';
      reportFrame.srcdoc = lastReportHTML;
      downloadReportBtn.style.display = 'inline-block';
      reportFrame.scrollIntoView({behavior:'smooth'});
    } else { throw new Error('No report received'); }
  } catch(e) {
    status.className = 'status error';
    status.textContent = 'Error: ' + e.message;
    progressContainer.className = 'progress-container';
  } finally {
    btn.disabled = false;
    stopBtn.style.display = 'none';
    document.getElementById('kill-btn').style.display = 'none';
  }
}

function buildProcessDSL() {
  const name = document.getElementById('process-name').value || 'unnamed';
  let dsl = 'PROCESS ' + name + ':\n\n';
  document.querySelectorAll('#process-steps > div').forEach(row => {
    const type = row.dataset.stepType;
    if (type === 'wait') {
      dsl += 'wait ' + (row.querySelector('.step-wait-ms').value || '0') + '\n\n';
    } else if (type === 'echo') {
      dsl += 'echo: ' + (row.querySelector('.step-echo').value || '') + '\n\n';
    } else {
      const method = row.querySelector('.step-method').value;
      const url = row.querySelector('.step-url').value;
      dsl += method + ' ' + url + '\n';
      const headers = row.querySelector('.step-headers').value.trim();
      if (headers) headers.split('\n').forEach(h => { const idx = h.indexOf(':'); if (idx > 0) dsl += '  header ' + h.trim() + '\n'; });
      const body = row.querySelector('.step-body').value.trim();
      if (body) dsl += '  body ' + body + '\n';
      const noRedirect = row.querySelector('.step-no-redirect') && row.querySelector('.step-no-redirect').checked;
      if (noRedirect) dsl += '  no_redirect\n';
      row.querySelectorAll('.step-assertions > div').forEach(aRow => {
        const src = aRow.querySelector('.assert-source').value;
        const op = aRow.querySelector('.assert-op').value;
        const val = aRow.querySelector('.assert-value').value;
        dsl += '  assert ' + src + ' ' + op + ' ' + val + '\n';
      });
      const expectStatus = row.querySelector('.step-expect-status').value;
      if (expectStatus) dsl += '  expect_status ' + expectStatus + '\n';
      const expectBody = row.querySelector('.step-expect-body').value.trim();
      if (expectBody) dsl += '  expect_body ' + expectBody + '\n';
      const ffText = (row.querySelector('.step-form-fields') || {}).value || '';
      if (ffText.trim()) ffText.trim().split('\n').forEach(line => { dsl += '  form_field ' + line.trim() + '\n'; });
      const fileText = (row.querySelector('.step-form-files') || {}).value || '';
      if (fileText.trim()) fileText.trim().split('\n').forEach(line => { dsl += '  form_file ' + line.trim() + '\n'; });
      dsl += '\n';
    }
  });
  dsl += 'END\n\n';
  const csv = document.getElementById('process-csv').value.trim();
  if (csv) dsl += 'DATA csv:\n' + csv + '\nEND\n\n';
  document.querySelectorAll('#process-phases .phase-row').forEach(row => {
    const from = row.querySelector('.pphase-from').value || '0';
    const to = row.querySelector('.pphase-to').value || '1';
    const rps = row.querySelector('.pphase-rps').value || '1';
    const dist = row.querySelector('.pphase-dist').value;
    const rpsEnd = row.querySelector('.pphase-rps-end').value;
    if (dist === 'ramp' && rpsEnd) {
      dsl += 'phase ' + from + '-' + to + 's, rps:' + rps + '-' + rpsEnd + ', dist:ramp\n';
    } else {
      dsl += 'phase ' + from + '-' + to + 's, rps:' + rps + ', dist:' + dist + '\n';
    }
  });
  return dsl;
}

function downloadProcessScript() {
  const dsl = buildProcessDSL();
  const name = document.getElementById('process-script-name').value.trim() || document.getElementById('process-name').value.trim() || 'process';
  const blob = new Blob([dsl], {type: 'text/plain'});
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name + '.lt';
  a.click();
  URL.revokeObjectURL(url);
}

async function saveProcessScript() {
  const name = document.getElementById('process-script-name').value.trim();
  if (!name) { alert('Enter a process name'); return; }
  const dsl = buildProcessDSL();
  const resp = await fetch('/api/scripts/save', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({name: 'process-' + name, script: dsl}) });
  if (resp.ok) { refreshProcessScriptList(); } else { alert('Save failed: ' + await resp.text()); }
}

async function loadProcessScript(name) {
  const resp = await fetch('/api/scripts/load?name=' + encodeURIComponent(name));
  if (!resp.ok) { alert('Load failed: ' + await resp.text()); return; }
  const data = await resp.json();
  loadProcessFromDSL(data.script);
  document.getElementById('process-script-name').value = name.replace(/^process-/, '');
}

async function deleteProcessScript(name, ev) {
  ev.stopPropagation();
  if (!confirm('Delete process "' + name + '"?')) return;
  await fetch('/api/scripts/delete?name=' + encodeURIComponent(name), { method: 'DELETE' });
  refreshProcessScriptList();
}

async function refreshProcessScriptList() {
  const resp = await fetch('/api/scripts');
  const names = await resp.json();
  const container = document.getElementById('saved-process-scripts');
  container.innerHTML = '';
  names.filter(n => n.startsWith('process-')).forEach(n => {
    const display = n.replace(/^process-/, '');
    const chip = document.createElement('span');
    chip.className = 'saved-chip';
    chip.onclick = () => loadProcessScript(n);
    chip.innerHTML = display + ' <span class="chip-delete" onclick="deleteProcessScript(\'' + n + '\', event)">&#x2715;</span>';
    container.appendChild(chip);
  });
}

function loadProcessFromDSL(dsl) {
  const stepsContainer = document.getElementById('process-steps');
  stepsContainer.innerHTML = '';
  const phasesContainer = document.getElementById('process-phases');
  phasesContainer.innerHTML = '';
  document.getElementById('process-csv').value = '';
  const lines = dsl.split('\n');
  let inProcess = false;
  let inData = false;
  let csvLines = [];
  let currentStepLines = [];
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const trimmed = line.trim();
    if (trimmed.startsWith('PROCESS ')) {
      inProcess = true;
      const name = trimmed.replace('PROCESS ', '').replace(':', '').trim();
      document.getElementById('process-name').value = name;
      continue;
    }
    if (trimmed === 'END' && inProcess) { flushStep(stepsContainer, currentStepLines); currentStepLines = []; inProcess = false; continue; }
    if (trimmed === 'END' && inData) { document.getElementById('process-csv').value = csvLines.join('\n'); csvLines = []; inData = false; continue; }
    if (trimmed.startsWith('DATA csv')) { inData = true; continue; }
    if (inData) { csvLines.push(trimmed); continue; }
    if (inProcess) {
      if (trimmed === '') { flushStep(stepsContainer, currentStepLines); currentStepLines = []; continue; }
      currentStepLines.push(trimmed);
      continue;
    }
    if (trimmed.startsWith('phase ')) {
      const m = trimmed.match(/phase\s+(\d+)-(\d+)s,\s*rps:(\d+)(?:-(\d+))?,\s*dist:(\w+)/);
      if (m) {
        const row = document.createElement('div');
        row.className = 'phase-row';
        const rpsEnd = m[4] || '';
        row.innerHTML = '<input type="number" value="'+m[1]+'" min="0" class="pphase-from"><input type="number" value="'+m[2]+'" min="1" class="pphase-to"><input type="number" value="'+m[3]+'" min="1" class="pphase-rps"><input type="number" value="'+rpsEnd+'" min="1" class="pphase-rps-end" placeholder="-" title="RPS End (for ramp)"><select class="pphase-dist" onchange="toggleRpsEnd(this)"><option value="uniform"'+(m[5]==='uniform'?' selected':'')+'>uniform</option><option value="random"'+(m[5]==='random'?' selected':'')+'>random</option><option value="burst"'+(m[5]==='burst'?' selected':'')+'>burst</option><option value="ramp"'+(m[5]==='ramp'?' selected':'')+'>ramp</option></select><button class="btn btn-sm btn-danger" onclick="this.parentElement.remove()">&#x2715;</button>';
        phasesContainer.appendChild(row);
      }
    }
  }
}

function flushStep(container, lines) {
  if (!lines.length) return;
  const first = lines[0];
  if (first.startsWith('wait')) {
    const ms = first.replace('wait:', '').replace('wait ', '').trim();
    addProcessStep('wait');
    const last = container.lastElementChild;
    last.querySelector('.step-wait-ms').value = ms;
    return;
  }
  if (first.startsWith('echo:')) {
    addProcessStep('echo');
    const last = container.lastElementChild;
    last.querySelector('.step-echo').value = first.replace('echo:', '').trim();
    return;
  }
  const methodMatch = first.match(/^(GET|POST|PUT|DELETE|PATCH)\s+(.*)/);
  if (!methodMatch) return;
  addProcessStep('request');
  const row = container.lastElementChild;
  row.querySelector('.step-method').value = methodMatch[1];
  row.querySelector('.step-url').value = methodMatch[2];
  const headers = [];
  let body = '';
  for (let i = 1; i < lines.length; i++) {
    const l = lines[i].trim();
    if (l.startsWith('header ')) headers.push(l.replace('header ', ''));
    else if (l.startsWith('body ')) body = l.replace('body ', '');
    else if (l === 'no_redirect' && row.querySelector('.step-no-redirect')) row.querySelector('.step-no-redirect').checked = true;
    else if (l.startsWith('expect_status ')) row.querySelector('.step-expect-status').value = l.replace('expect_status ', '');
    else if (l.startsWith('expect_body ')) row.querySelector('.step-expect-body').value = l.replace('expect_body ', '');
  }
  if (headers.length) row.querySelector('.step-headers').value = headers.join('\n');
  if (body) row.querySelector('.step-body').value = body;
}

function importProcessFile(input) {
  const file = input.files[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = function(e) {
    loadProcessFromDSL(e.target.result);
    input.value = '';
  };
  reader.readAsText(file);
}

function importScriptFile(input) {
  const file = input.files[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = function(e) {
    document.getElementById('script-editor').value = e.target.result;
    input.value = '';
  };
  reader.readAsText(file);
}

document.addEventListener('DOMContentLoaded', () => { refreshConfigList(); refreshScriptList(); refreshProcessScriptList(); });
</script>
</body>
</html>`
