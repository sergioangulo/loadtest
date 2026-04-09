package main

import (
	"testing"
)

func TestCompileDSL_SingleScenario(t *testing.T) {
	script := `
set base: "https://api.example.com"

SCENARIO health:
GET {base}/health
  expect_status 200
phase 0-5s, rps:10, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(config.Requests) != 1 {
		t.Fatalf("expected 1 request, got %d", len(config.Requests))
	}
	if config.Requests[0].URL != "https://api.example.com/health" {
		t.Errorf("expected resolved URL, got %q", config.Requests[0].URL)
	}
}

func TestCompileDSL_MultipleScenarios(t *testing.T) {
	script := `
SCENARIO read:
GET https://api.example.com/items
  expect_status 200

SCENARIO write:
POST https://api.example.com/items
  header Content-Type: application/json
  body {"name":"test"}
  expect_status 201

phase 0-10s, rps:5, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(config.Requests) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(config.Requests))
	}
	if config.Requests[0].Method != "GET" {
		t.Errorf("expected GET for first request, got %s", config.Requests[0].Method)
	}
	if config.Requests[1].Method != "POST" {
		t.Errorf("expected POST for second request, got %s", config.Requests[1].Method)
	}
	if config.Requests[1].Body != `{"name":"test"}` {
		t.Errorf("expected body, got %q", config.Requests[1].Body)
	}
}

func TestCompileDSL_ScenarioWithData(t *testing.T) {
	script := `
DATA users:
  name
  "alice"
  "bob"
END

SCENARIO create:
POST https://api.example.com/users
  body {"name":"{users.name}"}
  expect_status 201

phase 0-5s, rps:2, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(config.Requests) != 2 {
		t.Fatalf("expected 2 requests (expanded from data), got %d", len(config.Requests))
	}
	if config.Requests[0].Body != `{"name":"alice"}` {
		t.Errorf("expected alice body, got %q", config.Requests[0].Body)
	}
	if config.Requests[1].Body != `{"name":"bob"}` {
		t.Errorf("expected bob body, got %q", config.Requests[1].Body)
	}
}
