package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebUI_HasCurlFileUploadInput(t *testing.T) {
	store := NewConfigStore(t.TempDir())
	handler := NewWebHandler(store)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	body := rec.Body.String()
	if !strings.Contains(body, "curl-file-input") {
		t.Error("config page missing curl file input element")
	}
	if !strings.Contains(body, "importCurlFile") {
		t.Error("config page missing importCurlFile function")
	}
}
