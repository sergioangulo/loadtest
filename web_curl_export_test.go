package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebUI_HasDownloadCurlButton(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	body := rec.Body.String()
	if !strings.Contains(body, "downloadCurl") {
		t.Error("config page missing downloadCurl function")
	}
	if !strings.Contains(body, "Download curl") {
		t.Error("config page missing 'Download curl' button")
	}
}

func TestWebAPI_GenerateCurl(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)

	configJSON := `{
		"request": {"method": "POST", "url": "https://example.com/api", "headers": [{"key":"Content-Type","value":"application/json"}], "body": "{\"a\":1}"},
		"phases": [{"from_second": 0, "to_second": 10, "rps": 5, "distribution": "uniform"}]
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/generate-curl", strings.NewReader(configJSON))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "curl") {
		t.Error("response should contain curl command")
	}
	if !strings.Contains(body, "https://example.com/api") {
		t.Error("response should contain the URL")
	}
	if !strings.Contains(body, "-X POST") {
		t.Error("response should contain -X POST")
	}
}
