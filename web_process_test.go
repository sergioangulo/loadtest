package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebAPI_RunProcessSSE(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	payload := `{
		"process": {
			"name": "health_flow",
			"steps": [
				{"request": {"method": "GET", "url": "` + server.URL + `/step1"}},
				{"request": {"method": "GET", "url": "` + server.URL + `/step2"}}
			]
		},
		"phases": [{"from_second": 0, "to_second": 1, "rps": 2, "distribution": "uniform"}]
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/run-process", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "event: progress") {
		t.Error("expected SSE progress events")
	}
	if !strings.Contains(body, "event: report") {
		t.Error("expected SSE report event")
	}
}

func TestWebAPI_RunProcessWithData(t *testing.T) {
	var receivedPaths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPaths = append(receivedPaths, r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	payload := `{
		"process": {
			"name": "with_data",
			"steps": [
				{"request": {"method": "GET", "url": "` + server.URL + `/{id}"}}
			]
		},
		"csv_data": "id\n42\n99\n",
		"phases": [{"from_second": 0, "to_second": 1, "rps": 2, "distribution": "uniform"}]
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/run-process", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "event: report") {
		t.Error("expected report event")
	}
}

func TestWebUI_ConfigPageHasProcessTab(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	body := rec.Body.String()
	requiredFragments := []string{
		"Process Editor",
		"tab-process",
		"process-steps",
		"process-csv",
		"runProcess",
	}
	for _, frag := range requiredFragments {
		if !strings.Contains(body, frag) {
			t.Errorf("config page missing fragment: %q", frag)
		}
	}
}

func TestWebUIProcessPhaseSelectorsIsolated(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	body := rec.Body.String()

	if strings.Contains(body, "document.querySelectorAll('.phase-row')") {
		t.Error("buildConfigFromVisual should use scoped selector, not global document.querySelectorAll('.phase-row')")
	}

	if strings.Contains(body, "document.querySelectorAll('.header-row')") {
		t.Error("buildConfigFromVisual should use scoped selector, not global document.querySelectorAll('.header-row')")
	}
}

func TestWebUIProcessTabHasDownloadAndSaveButtons(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	body := rec.Body.String()
	requiredFragments := []string{
		"downloadProcessScript()",
		"Download .lt",
		"process-script-name",
		"saveProcessScript()",
		"loadProcessScript(",
		"deleteProcessScript(",
		"saved-process-scripts",
		"importProcessFile(",
	}
	for _, frag := range requiredFragments {
		if !strings.Contains(body, frag) {
			t.Errorf("process tab missing fragment: %q", frag)
		}
	}
}

func TestWebUIScriptTabHasImportFileButton(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	body := rec.Body.String()
	if !strings.Contains(body, "importScriptFile(") {
		t.Error("script tab missing import file button: importScriptFile(")
	}
}

func TestWebAPI_RunProcessInvalid(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	payload := `{"process": {"name": "empty", "steps": []}}`
	req := httptest.NewRequest(http.MethodPost, "/api/run-process", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
