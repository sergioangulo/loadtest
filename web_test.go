package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWebUI_ServesConfigPage(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	requiredFragments := []string{
		"<html",
		"Load Tester",
		"URL",
		"Method",
		"Headers",
		"Body",
		"Phases",
		"Distribution",
		"Run Test",
	}
	for _, frag := range requiredFragments {
		if !strings.Contains(body, frag) {
			t.Errorf("config page missing fragment: %q", frag)
		}
	}
}

func TestWebUIHasRampDistribution(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	body := rec.Body.String()
	requiredFragments := []string{
		`value="ramp"`,
		"phase-rps-end",
		"pphase-rps-end",
		"rps_end",
	}
	for _, frag := range requiredFragments {
		if !strings.Contains(body, frag) {
			t.Errorf("UI missing ramp support fragment: %q", frag)
		}
	}
}

func TestWebUIServesDocsPage(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/docs", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	requiredFragments := []string{
		"<html",
		"Documentation",
		"PROCESS",
		"assert",
		"not_contains",
		"form_file",
		"form_field",
		"no_redirect",
		"DATA csv",
		"wait",
		"echo",
		"phase",
		".lt",
		"loadtester run -script",
		"MCP",
		"loadtester mcp",
		"build_load_test",
		"parse_curls",
		"explain_script",
		"validate_script",
		"mcpServers",
	}
	for _, frag := range requiredFragments {
		if !strings.Contains(body, frag) {
			t.Errorf("docs page missing fragment: %q", frag)
		}
	}
}

func TestWebUI_RunEndpointAcceptsConfig(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	configJSON := `{
		"request": {"method": "GET", "url": "http://localhost:1"},
		"phases": [{"from_second": 0, "to_second": 1, "rps": 1, "distribution": "uniform"}]
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(configJSON))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<html") {
		t.Error("expected HTML report in response body")
	}
}

func TestWebAPI_RunSSEStreamsProgressAndReport(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	configJSON := `{"request":{"method":"GET","url":"` + server.URL + `"},"phases":[{"from_second":0,"to_second":1,"rps":1,"distribution":"uniform"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(configJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "event: progress") {
		t.Error("expected SSE progress events in response")
	}
	if !strings.Contains(body, "event: report") {
		t.Error("expected SSE report event in response")
	}
	if !strings.Contains(body, "<html") {
		t.Error("expected HTML report in final SSE event data")
	}
}

func TestWebAPI_StopCancelsRunningTest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	configJSON := `{"request":{"method":"GET","url":"` + server.URL + `"},"phases":[{"from_second":0,"to_second":10,"rps":1,"distribution":"uniform"}]}`

	done := make(chan string, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(configJSON))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		done <- rec.Body.String()
	}()

	time.Sleep(2 * time.Second)

	stopReq := httptest.NewRequest(http.MethodPost, "/api/stop", nil)
	stopRec := httptest.NewRecorder()
	handler.ServeHTTP(stopRec, stopReq)

	if stopRec.Code != http.StatusOK {
		t.Fatalf("stop: expected 200, got %d", stopRec.Code)
	}

	body := <-done
	if !strings.Contains(body, "event: report") {
		t.Error("expected partial report after stop")
	}
}

func TestWebAPI_KillReturnsImmediately(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(10 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	configJSON := `{"request":{"method":"GET","url":"` + server.URL + `"},"phases":[{"from_second":0,"to_second":10,"rps":1,"distribution":"uniform"}]}`

	done := make(chan string, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(configJSON))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		done <- rec.Body.String()
	}()

	time.Sleep(2 * time.Second)

	killReq := httptest.NewRequest(http.MethodPost, "/api/kill", nil)
	killRec := httptest.NewRecorder()
	handler.ServeHTTP(killRec, killReq)

	if killRec.Code != http.StatusOK {
		t.Fatalf("kill: expected 200, got %d", killRec.Code)
	}

	select {
	case body := <-done:
		if !strings.Contains(body, "event: report") {
			t.Error("expected partial report after kill")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("kill did not unblock the SSE handler within 5s")
	}
}

func TestWebAPI_ParseCurl(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	curlJSON := `{"curl":"curl -X POST 'https://example.com/api' -H 'Content-Type: application/json' --data-raw '{\"key\":\"val\"}'}"}`
	req := httptest.NewRequest(http.MethodPost, "/api/parse-curl", strings.NewReader(curlJSON))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var result RequestConfig
	json.Unmarshal(rec.Body.Bytes(), &result)
	if result.Method != "POST" {
		t.Errorf("expected POST, got %s", result.Method)
	}
	if result.URL != "https://example.com/api" {
		t.Errorf("expected URL, got %s", result.URL)
	}
}

func TestWebAPI_SaveAndLoadConfig(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	saveBody := `{"name":"my-test","config":{"request":{"method":"GET","url":"https://example.com"},"phases":[{"from_second":0,"to_second":5,"rps":2,"distribution":"uniform"}]}}`
	req := httptest.NewRequest(http.MethodPost, "/api/configs/save", strings.NewReader(saveBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("save: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/configs/load?name=my-test", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("load: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var loaded TestConfig
	json.Unmarshal(rec.Body.Bytes(), &loaded)
	if loaded.Request.Method != "GET" {
		t.Errorf("expected GET, got %s", loaded.Request.Method)
	}
}

func TestWebAPI_ListConfigs(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "https://example.com"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 1, RPS: 1, Distribution: DistUniform}},
	}
	store.Save("one", config)
	store.Save("two", config)

	req := httptest.NewRequest(http.MethodGet, "/api/configs", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var names []string
	json.Unmarshal(rec.Body.Bytes(), &names)
	if len(names) != 2 {
		t.Errorf("expected 2 configs, got %d", len(names))
	}
}

func TestWebUIStopButtonShowsKillConfirmation(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	body := rec.Body.String()
	requiredFragments := []string{
		"stop-btn",
		"kill-btn",
		"killTest()",
		"Kill",
	}
	for _, frag := range requiredFragments {
		if !strings.Contains(body, frag) {
			t.Errorf("stop/kill UI missing fragment: %q", frag)
		}
	}
}

func TestWebAPI_DeleteConfig(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "https://example.com"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 1, RPS: 1, Distribution: DistUniform}},
	}
	store.Save("to-remove", config)

	req := httptest.NewRequest(http.MethodDelete, "/api/configs/delete?name=to-remove", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	names, _ := store.List()
	if len(names) != 0 {
		t.Errorf("expected 0 configs after delete, got %d", len(names))
	}
}
