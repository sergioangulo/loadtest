package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebAPI_ExplainScript(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	script := `
set base: "https://api.example.com"
GET {base}/health
  expect_status 200
phase 0-5s, rps:10, dist:uniform
`
	body := `{"script":` + jsonString(script) + `}`
	req := httptest.NewRequest(http.MethodPost, "/api/explain-script", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	result := rec.Body.String()
	if !strings.Contains(result, "GET https://api.example.com/health") {
		t.Error("expected explain output to contain resolved GET URL")
	}
	if !strings.Contains(result, "phase") {
		t.Error("expected explain output to contain phase info")
	}
}

func TestWebAPI_RunScriptSSE(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	script := "GET " + server.URL + "/test\nphase 0-1s, rps:1, dist:uniform\n"
	body := `{"script":` + jsonString(script) + `}`
	req := httptest.NewRequest(http.MethodPost, "/api/run-script", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	result := rec.Body.String()
	if !strings.Contains(result, "event: progress") {
		t.Error("expected SSE progress events")
	}
	if !strings.Contains(result, "event: report") {
		t.Error("expected SSE report event")
	}
}

func TestWebAPI_RunScriptInvalidDSL(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	body := `{"script":"GET https://example.com\n"}`
	req := httptest.NewRequest(http.MethodPost, "/api/run-script", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for script with no phases, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestWebUI_ConfigPageHasScriptTab(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	body := rec.Body.String()
	requiredFragments := []string{
		"Script Editor",
		"script-editor",
		"explainScript",
		"saveScript",
		"Syntax Reference",
		"DATA",
		"SCENARIO",
	}
	for _, frag := range requiredFragments {
		if !strings.Contains(body, frag) {
			t.Errorf("config page missing fragment: %q", frag)
		}
	}
}

func TestWebAPI_SaveAndLoadScript(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	saveBody := `{"name":"my-test","script":"GET https://api.example.com/health\nphase 0-5s, rps:10, dist:uniform\n"}`
	req := httptest.NewRequest(http.MethodPost, "/api/scripts/save", strings.NewReader(saveBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/scripts/load?name=my-test", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("load: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "api.example.com") {
		t.Error("expected loaded script to contain URL")
	}
}

func jsonString(s string) string {
	escaped := strings.ReplaceAll(s, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	escaped = strings.ReplaceAll(escaped, "\n", `\n`)
	escaped = strings.ReplaceAll(escaped, "\t", `\t`)
	return `"` + escaped + `"`
}
