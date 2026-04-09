package main

import (
	"testing"
)

func TestParseDSLData_BasicCSV(t *testing.T) {
	block := `name, email
"john", "john@test.com"
"jane", "jane@test.com"`

	data, err := parseDSLData(block)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(data.Headers) != 2 {
		t.Fatalf("expected 2 headers, got %d", len(data.Headers))
	}
	if data.Headers[0] != "name" || data.Headers[1] != "email" {
		t.Errorf("expected [name, email], got %v", data.Headers)
	}
	if len(data.Rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(data.Rows))
	}
	if data.Rows[0]["name"] != "john" {
		t.Errorf("expected john, got %q", data.Rows[0]["name"])
	}
	if data.Rows[1]["email"] != "jane@test.com" {
		t.Errorf("expected jane@test.com, got %q", data.Rows[1]["email"])
	}
}

func TestParseDSLData_SkipsEmptyLines(t *testing.T) {
	block := `id
"1"

"2"`
	data, err := parseDSLData(block)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(data.Rows) != 2 {
		t.Errorf("expected 2 rows, got %d", len(data.Rows))
	}
}

func TestCompileDSL_DataBlockExpandsRequests(t *testing.T) {
	script := `
DATA users:
  name, email
  "john", "john@test.com"
  "jane", "jane@test.com"
END

set base: "https://api.example.com"

POST {base}/users
  header Content-Type: application/json
  body {"name": "{users.name}", "email": "{users.email}"}
  expect_status 201

phase 0-5s, rps:2, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(config.Requests) != 2 {
		t.Fatalf("expected 2 requests (one per data row), got %d", len(config.Requests))
	}
	if config.Requests[0].Body != `{"name": "john", "email": "john@test.com"}` {
		t.Errorf("expected expanded body for row 0, got %q", config.Requests[0].Body)
	}
	if config.Requests[1].Body != `{"name": "jane", "email": "jane@test.com"}` {
		t.Errorf("expected expanded body for row 1, got %q", config.Requests[1].Body)
	}
}

func TestCompileDSL_DataBlockExpandsURL(t *testing.T) {
	script := `
DATA endpoints:
  path
  "/health"
  "/status"
END

GET https://api.example.com{endpoints.path}

phase 0-5s, rps:1, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(config.Requests) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(config.Requests))
	}
	if config.Requests[0].URL != "https://api.example.com/health" {
		t.Errorf("expected /health URL, got %q", config.Requests[0].URL)
	}
	if config.Requests[1].URL != "https://api.example.com/status" {
		t.Errorf("expected /status URL, got %q", config.Requests[1].URL)
	}
}
