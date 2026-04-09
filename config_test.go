package main

import (
	"testing"
)

func TestValidateTestConfig_RejectsEmptyURL(t *testing.T) {
	config := &TestConfig{
		Request: RequestConfig{Method: "GET", URL: ""},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 5, RPS: 1, Distribution: DistUniform}},
	}
	err := ValidateTestConfig(config)
	if err == nil {
		t.Fatal("expected error for empty URL, got nil")
	}
}

func TestValidateTestConfig_RejectsNoPhases(t *testing.T) {
	config := &TestConfig{
		Request: RequestConfig{Method: "GET", URL: "https://example.com"},
		Phases:  []Phase{},
	}
	err := ValidateTestConfig(config)
	if err == nil {
		t.Fatal("expected error for empty phases, got nil")
	}
}

func TestValidateTestConfig_RejectsInvalidRPS(t *testing.T) {
	config := &TestConfig{
		Request: RequestConfig{Method: "GET", URL: "https://example.com"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 5, RPS: 0, Distribution: DistUniform}},
	}
	err := ValidateTestConfig(config)
	if err == nil {
		t.Fatal("expected error for rps=0, got nil")
	}
}

func TestValidateTestConfig_RejectsInvalidTimeRange(t *testing.T) {
	config := &TestConfig{
		Request: RequestConfig{Method: "GET", URL: "https://example.com"},
		Phases:  []Phase{{FromSecond: 10, ToSecond: 5, RPS: 1, Distribution: DistUniform}},
	}
	err := ValidateTestConfig(config)
	if err == nil {
		t.Fatal("expected error for from_second > to_second, got nil")
	}
}

func TestValidateTestConfig_AcceptsValidConfig(t *testing.T) {
	config := &TestConfig{
		Request: RequestConfig{Method: "POST", URL: "https://example.com/api"},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 10, RPS: 5, Distribution: DistUniform},
			{FromSecond: 10, ToSecond: 20, RPS: 10, Distribution: DistRandom},
		},
	}
	err := ValidateTestConfig(config)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseTestConfig_DefaultTimeout(t *testing.T) {
	jsonInput := []byte(`{
		"request": {"method": "GET", "url": "https://example.com"},
		"phases": [{"from_second": 0, "to_second": 5, "rps": 1, "distribution": "uniform"}]
	}`)
	config, err := ParseTestConfig(jsonInput)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.TimeoutSeconds != 300 {
		t.Errorf("expected default timeout 300s, got %d", config.TimeoutSeconds)
	}
}

func TestParseTestConfig_CustomTimeout(t *testing.T) {
	jsonInput := []byte(`{
		"request": {"method": "GET", "url": "https://example.com"},
		"phases": [{"from_second": 0, "to_second": 5, "rps": 1, "distribution": "uniform"}],
		"timeout_seconds": 60
	}`)
	config, err := ParseTestConfig(jsonInput)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.TimeoutSeconds != 60 {
		t.Errorf("expected timeout 60s, got %d", config.TimeoutSeconds)
	}
}

func TestParseTestConfig_DefaultConnectionPool(t *testing.T) {
	jsonInput := []byte(`{
		"request": {"method": "GET", "url": "https://example.com"},
		"phases": [{"from_second": 0, "to_second": 5, "rps": 1, "distribution": "uniform"}]
	}`)
	config, err := ParseTestConfig(jsonInput)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.MaxConnsPerHost != 1000 {
		t.Errorf("expected default MaxConnsPerHost 1000, got %d", config.MaxConnsPerHost)
	}
}

func TestParseTestConfig_CustomConnectionPool(t *testing.T) {
	jsonInput := []byte(`{
		"request": {"method": "GET", "url": "https://example.com"},
		"phases": [{"from_second": 0, "to_second": 5, "rps": 1, "distribution": "uniform"}],
		"max_conns_per_host": 50
	}`)
	config, err := ParseTestConfig(jsonInput)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.MaxConnsPerHost != 50 {
		t.Errorf("expected MaxConnsPerHost 50, got %d", config.MaxConnsPerHost)
	}
}

func TestParseTestConfig_RampDistribution(t *testing.T) {
	jsonInput := []byte(`{
		"request": {"method": "GET", "url": "https://example.com"},
		"phases": [{"from_second": 0, "to_second": 5, "rps": 10, "rps_end": 50, "distribution": "ramp"}]
	}`)
	config, err := ParseTestConfig(jsonInput)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.Phases[0].Distribution != DistRamp {
		t.Errorf("expected ramp distribution, got %s", config.Phases[0].Distribution)
	}
	if config.Phases[0].RPSEnd != 50 {
		t.Errorf("expected RPSEnd 50, got %d", config.Phases[0].RPSEnd)
	}
}

func TestParseTestConfig_TLSConfig(t *testing.T) {
	jsonInput := []byte(`{
		"request": {"method": "GET", "url": "https://example.com"},
		"phases": [{"from_second": 0, "to_second": 5, "rps": 1, "distribution": "uniform"}],
		"tls": {"insecure_skip_verify": true, "cert_file": "/tmp/cert.pem", "key_file": "/tmp/key.pem"}
	}`)
	config, err := ParseTestConfig(jsonInput)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !config.TLS.InsecureSkipVerify {
		t.Error("expected InsecureSkipVerify true")
	}
	if config.TLS.CertFile != "/tmp/cert.pem" {
		t.Errorf("expected cert path, got %s", config.TLS.CertFile)
	}
	if config.TLS.KeyFile != "/tmp/key.pem" {
		t.Errorf("expected key path, got %s", config.TLS.KeyFile)
	}
}

func TestParseTestConfig_ThinkTime(t *testing.T) {
	jsonInput := []byte(`{
		"request": {"method": "GET", "url": "https://example.com"},
		"phases": [{"from_second": 0, "to_second": 5, "rps": 1, "distribution": "uniform"}],
		"think_time_ms": 250
	}`)
	config, err := ParseTestConfig(jsonInput)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.ThinkTimeMs != 250 {
		t.Errorf("expected ThinkTimeMs 250, got %d", config.ThinkTimeMs)
	}
}

func TestParseTestConfig_MultipleRequests(t *testing.T) {
	jsonInput := []byte(`{
		"requests": [
			{"method": "GET", "url": "https://example.com/a"},
			{"method": "POST", "url": "https://example.com/b", "body": "test"}
		],
		"phases": [{"from_second": 0, "to_second": 5, "rps": 1, "distribution": "uniform"}]
	}`)
	config, err := ParseTestConfig(jsonInput)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(config.Requests) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(config.Requests))
	}
	if config.Requests[0].URL != "https://example.com/a" {
		t.Errorf("expected first URL /a, got %s", config.Requests[0].URL)
	}
	if config.Requests[1].Method != "POST" {
		t.Errorf("expected second method POST, got %s", config.Requests[1].Method)
	}
}

func TestParseTestConfig_SingleRequestBackcompat(t *testing.T) {
	jsonInput := []byte(`{
		"request": {"method": "GET", "url": "https://example.com"},
		"phases": [{"from_second": 0, "to_second": 5, "rps": 1, "distribution": "uniform"}]
	}`)
	config, err := ParseTestConfig(jsonInput)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(config.Requests) != 1 {
		t.Fatalf("expected 1 request from backcompat, got %d", len(config.Requests))
	}
	if config.Requests[0].URL != "https://example.com" {
		t.Errorf("expected URL https://example.com, got %s", config.Requests[0].URL)
	}
}

func TestParseTestConfig_ValidJSON(t *testing.T) {
	jsonInput := []byte(`{
		"request": {
			"method": "POST",
			"url": "https://example.com/api",
			"headers": [
				{"key": "Content-Type", "value": "application/json"},
				{"key": "Authorization", "value": "Bearer token123"}
			],
			"body": "{\"name\":\"test\"}"
		},
		"phases": [
			{"from_second": 0, "to_second": 10, "rps": 5, "distribution": "uniform"},
			{"from_second": 10, "to_second": 20, "rps": 10, "distribution": "random"},
			{"from_second": 20, "to_second": 30, "rps": 20, "distribution": "burst"}
		]
	}`)

	config, err := ParseTestConfig(jsonInput)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if config.Request.Method != "POST" {
		t.Errorf("expected method POST, got %s", config.Request.Method)
	}
	if config.Request.URL != "https://example.com/api" {
		t.Errorf("expected url https://example.com/api, got %s", config.Request.URL)
	}
	if len(config.Request.Headers) != 2 {
		t.Fatalf("expected 2 headers, got %d", len(config.Request.Headers))
	}
	if config.Request.Headers[0].Key != "Content-Type" {
		t.Errorf("expected header key Content-Type, got %s", config.Request.Headers[0].Key)
	}
	if config.Request.Body != `{"name":"test"}` {
		t.Errorf("unexpected body: %s", config.Request.Body)
	}
	if len(config.Phases) != 3 {
		t.Fatalf("expected 3 phases, got %d", len(config.Phases))
	}
	if config.Phases[0].RPS != 5 {
		t.Errorf("expected phase 0 rps=5, got %d", config.Phases[0].RPS)
	}
	if config.Phases[1].Distribution != DistRandom {
		t.Errorf("expected phase 1 distribution=random, got %s", config.Phases[1].Distribution)
	}
	if config.Phases[2].FromSecond != 20 || config.Phases[2].ToSecond != 30 {
		t.Errorf("unexpected phase 2 time range")
	}
}
