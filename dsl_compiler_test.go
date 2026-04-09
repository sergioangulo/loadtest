package main

import (
	"testing"
)

func TestCompileDSL_SimpleGETWithPhase(t *testing.T) {
	script := `
GET https://api.example.com/health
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
	if config.Requests[0].Method != "GET" {
		t.Errorf("expected GET, got %s", config.Requests[0].Method)
	}
	if config.Requests[0].URL != "https://api.example.com/health" {
		t.Errorf("expected URL, got %s", config.Requests[0].URL)
	}
	if config.Requests[0].ExpectedStatus != 200 {
		t.Errorf("expected status 200, got %d", config.Requests[0].ExpectedStatus)
	}
	if len(config.Phases) != 1 {
		t.Fatalf("expected 1 phase, got %d", len(config.Phases))
	}
	if config.Phases[0].RPS != 10 {
		t.Errorf("expected RPS 10, got %d", config.Phases[0].RPS)
	}
	if config.Phases[0].FromSecond != 0 || config.Phases[0].ToSecond != 5 {
		t.Errorf("expected 0-5s, got %d-%d", config.Phases[0].FromSecond, config.Phases[0].ToSecond)
	}
}

func TestCompileDSL_MultipleRequestsWithHeaders(t *testing.T) {
	script := `
GET https://api.example.com/a
  header Authorization: Bearer token123

POST https://api.example.com/b
  header Content-Type: application/json
  body {"key":"value"}
  expect_status 201
  expect_body created

phase 0-10s, rps:5, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(config.Requests) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(config.Requests))
	}
	if len(config.Requests[0].Headers) != 1 {
		t.Fatalf("expected 1 header on first request, got %d", len(config.Requests[0].Headers))
	}
	if config.Requests[0].Headers[0].Value != "Bearer token123" {
		t.Errorf("expected Bearer header, got %q", config.Requests[0].Headers[0].Value)
	}
	if config.Requests[1].Body != `{"key":"value"}` {
		t.Errorf("expected body, got %q", config.Requests[1].Body)
	}
	if config.Requests[1].ExpectedStatus != 201 {
		t.Errorf("expected 201, got %d", config.Requests[1].ExpectedStatus)
	}
	if config.Requests[1].BodyContains != "created" {
		t.Errorf("expected body contains 'created', got %q", config.Requests[1].BodyContains)
	}
}

func TestCompileDSL_RampPhase(t *testing.T) {
	script := `
GET https://api.example.com/load
phase 0-30s, rps:5-100, dist:ramp
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.Phases[0].Distribution != DistRamp {
		t.Errorf("expected ramp, got %s", config.Phases[0].Distribution)
	}
	if config.Phases[0].RPS != 5 {
		t.Errorf("expected RPS 5, got %d", config.Phases[0].RPS)
	}
	if config.Phases[0].RPSEnd != 100 {
		t.Errorf("expected RPSEnd 100, got %d", config.Phases[0].RPSEnd)
	}
}

func TestCompileDSL_ConfigDirectives(t *testing.T) {
	script := `
GET https://api.example.com/test
timeout 60s
think_time 500ms
connections 200
phase 0-5s, rps:1, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.TimeoutSeconds != 60 {
		t.Errorf("expected timeout 60, got %d", config.TimeoutSeconds)
	}
	if config.ThinkTimeMs != 500 {
		t.Errorf("expected think_time 500, got %d", config.ThinkTimeMs)
	}
	if config.MaxConnsPerHost != 200 {
		t.Errorf("expected connections 200, got %d", config.MaxConnsPerHost)
	}
}

func TestCompileDSL_Asserts(t *testing.T) {
	script := `
GET https://api.example.com/test
phase 0-5s, rps:1, dist:uniform
assert p99 < 200ms
assert error_rate < 5.0
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.Thresholds.MaxP99Ms != 200 {
		t.Errorf("expected p99 threshold 200, got %.1f", config.Thresholds.MaxP99Ms)
	}
	if config.Thresholds.MaxErrorRate != 5.0 {
		t.Errorf("expected error_rate threshold 5.0, got %.1f", config.Thresholds.MaxErrorRate)
	}
}

func TestCompileDSL_VariableSubstitution(t *testing.T) {
	script := `
set base: "https://api.example.com"
GET {base}/health
phase 0-5s, rps:1, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.Requests[0].URL != "https://api.example.com/health" {
		t.Errorf("expected resolved URL, got %q", config.Requests[0].URL)
	}
}
