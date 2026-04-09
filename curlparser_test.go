package main

import (
	"testing"
)

func TestParseCurl_SimpleGET(t *testing.T) {
	curl := `curl 'https://example.com/api'`

	req, err := ParseCurl(curl)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Method != "GET" {
		t.Errorf("expected GET, got %s", req.Method)
	}
	if req.URL != "https://example.com/api" {
		t.Errorf("expected URL https://example.com/api, got %s", req.URL)
	}
}

func TestParseCurl_POSTWithHeaders(t *testing.T) {
	curl := `curl -X POST 'https://example.com/api' -H 'Content-Type: application/json' -H 'Authorization: Bearer token123'`

	req, err := ParseCurl(curl)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Method != "POST" {
		t.Errorf("expected POST, got %s", req.Method)
	}
	if len(req.Headers) != 2 {
		t.Fatalf("expected 2 headers, got %d", len(req.Headers))
	}
	if req.Headers[0].Key != "Content-Type" || req.Headers[0].Value != "application/json" {
		t.Errorf("unexpected header 0: %+v", req.Headers[0])
	}
	if req.Headers[1].Key != "Authorization" || req.Headers[1].Value != "Bearer token123" {
		t.Errorf("unexpected header 1: %+v", req.Headers[1])
	}
}

func TestParseCurl_DataRaw(t *testing.T) {
	curl := `curl 'https://example.com/api' -H 'Content-Type: application/json' --data-raw '{"name":"test"}'`

	req, err := ParseCurl(curl)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Method != "POST" {
		t.Errorf("expected POST (implied by --data-raw), got %s", req.Method)
	}
	if req.Body != `{"name":"test"}` {
		t.Errorf("unexpected body: %s", req.Body)
	}
}

func TestParseCurl_DataFlag(t *testing.T) {
	curl := `curl -X PUT https://example.com/api -d '{"key":"value"}'`

	req, err := ParseCurl(curl)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Method != "PUT" {
		t.Errorf("expected PUT, got %s", req.Method)
	}
	if req.Body != `{"key":"value"}` {
		t.Errorf("unexpected body: %s", req.Body)
	}
}

func TestParseCurl_DoubleQuotedURL(t *testing.T) {
	curl := `curl "https://example.com/path?q=1&b=2"`

	req, err := ParseCurl(curl)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.URL != "https://example.com/path?q=1&b=2" {
		t.Errorf("unexpected URL: %s", req.URL)
	}
}

func TestParseCurl_ComplexRealWorld(t *testing.T) {
	curl := `curl 'https://api.example.com/translations/suggestions' \
  -H 'sec-ch-ua-platform: "macOS"' \
  -H 'Content-Type: application/json' \
  -H 'User-Agent: Mozilla/5.0' \
  --data-raw '{"file_id":"abc123","locale":"es"}'`

	req, err := ParseCurl(curl)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Method != "POST" {
		t.Errorf("expected POST, got %s", req.Method)
	}
	if req.URL != "https://api.example.com/translations/suggestions" {
		t.Errorf("unexpected URL: %s", req.URL)
	}
	if len(req.Headers) != 3 {
		t.Fatalf("expected 3 headers, got %d", len(req.Headers))
	}
	if req.Body != `{"file_id":"abc123","locale":"es"}` {
		t.Errorf("unexpected body: %s", req.Body)
	}
}

func TestParseCurl_EmptyInput(t *testing.T) {
	_, err := ParseCurl("")
	if err == nil {
		t.Fatal("expected error for empty input")
	}
}
