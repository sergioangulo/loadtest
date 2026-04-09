package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestExecuteMultipartUpload(t *testing.T) {
	var receivedContentType string
	var receivedTheme string
	var receivedFileName string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedContentType = r.Header.Get("Content-Type")
		err := r.ParseMultipartForm(10 << 20)
		if err != nil {
			t.Fatalf("failed to parse multipart: %v", err)
		}
		receivedTheme = r.FormValue("theme")
		file, header, err := r.FormFile("image")
		if err != nil {
			t.Fatalf("failed to get file: %v", err)
		}
		defer file.Close()
		receivedFileName = header.Filename
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.jpg")
	os.WriteFile(tmpFile, []byte("fake-image-data"), 0644)

	executor := NewExecutor(&http.Client{})
	config := RequestConfig{
		Method: "POST",
		URL:    server.URL + "/upload",
		FormFields: []FormField{
			{Name: "theme", Value: "dark_mode"},
		},
		FormFiles: []FormFile{
			{FieldName: "image", FilePath: tmpFile},
		},
	}

	result := executor.Execute(config, 0, 0)

	if result.Error != "" {
		t.Fatalf("unexpected error: %s", result.Error)
	}
	if result.StatusCode != 200 {
		t.Errorf("expected 200, got %d", result.StatusCode)
	}
	if receivedTheme != "dark_mode" {
		t.Errorf("expected theme=dark_mode, got %q", receivedTheme)
	}
	if receivedFileName != "test.jpg" {
		t.Errorf("expected filename=test.jpg, got %q", receivedFileName)
	}
	if len(receivedContentType) == 0 || receivedContentType[:19] != "multipart/form-data" {
		t.Errorf("expected multipart content-type, got %q", receivedContentType)
	}
}

func TestExecuteMultipartMissingFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	executor := NewExecutor(&http.Client{})
	config := RequestConfig{
		Method: "POST",
		URL:    server.URL + "/upload",
		FormFiles: []FormFile{
			{FieldName: "image", FilePath: "/nonexistent/file.jpg"},
		},
	}

	result := executor.Execute(config, 0, 0)

	if result.Error == "" {
		t.Fatal("expected error for missing file")
	}
}
