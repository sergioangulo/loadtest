package main

import (
	"testing"
)

func TestParseDSLLine_GETRequest(t *testing.T) {
	line := "GET https://api.example.com/health"
	cmd := parseDSLLine(line)
	if cmd.Kind != "request" {
		t.Fatalf("expected kind 'request', got %q", cmd.Kind)
	}
	if cmd.Method != "GET" {
		t.Errorf("expected method GET, got %q", cmd.Method)
	}
	if cmd.Value != "https://api.example.com/health" {
		t.Errorf("expected URL, got %q", cmd.Value)
	}
}

func TestParseDSLLine_POSTRequest(t *testing.T) {
	cmd := parseDSLLine("POST https://api.example.com/users")
	if cmd.Kind != "request" || cmd.Method != "POST" {
		t.Errorf("expected POST request, got kind=%q method=%q", cmd.Kind, cmd.Method)
	}
}

func TestParseDSLLine_Header(t *testing.T) {
	cmd := parseDSLLine("  header Content-Type: application/json")
	if cmd.Kind != "header" {
		t.Fatalf("expected kind 'header', got %q", cmd.Kind)
	}
	if cmd.Key != "Content-Type" {
		t.Errorf("expected key Content-Type, got %q", cmd.Key)
	}
	if cmd.Value != "application/json" {
		t.Errorf("expected value application/json, got %q", cmd.Value)
	}
}

func TestParseDSLLine_Body(t *testing.T) {
	cmd := parseDSLLine(`  body {"name":"test"}`)
	if cmd.Kind != "body" {
		t.Fatalf("expected kind 'body', got %q", cmd.Kind)
	}
	if cmd.Value != `{"name":"test"}` {
		t.Errorf("expected body content, got %q", cmd.Value)
	}
}

func TestParseDSLLine_ExpectStatus(t *testing.T) {
	cmd := parseDSLLine("  expect_status 201")
	if cmd.Kind != "expect_status" {
		t.Fatalf("expected kind 'expect_status', got %q", cmd.Kind)
	}
	if cmd.Value != "201" {
		t.Errorf("expected 201, got %q", cmd.Value)
	}
}

func TestParseDSLLine_ExpectBody(t *testing.T) {
	cmd := parseDSLLine("  expect_body healthy")
	if cmd.Kind != "expect_body" {
		t.Fatalf("expected kind 'expect_body', got %q", cmd.Kind)
	}
	if cmd.Value != "healthy" {
		t.Errorf("expected 'healthy', got %q", cmd.Value)
	}
}

func TestParseDSLLine_Phase(t *testing.T) {
	cmd := parseDSLLine("phase 0-10s, rps:50, dist:uniform")
	if cmd.Kind != "phase" {
		t.Fatalf("expected kind 'phase', got %q", cmd.Kind)
	}
	if cmd.Value != "0-10s, rps:50, dist:uniform" {
		t.Errorf("unexpected value %q", cmd.Value)
	}
}

func TestParseDSLLine_SetVariable(t *testing.T) {
	cmd := parseDSLLine(`set base_url: "https://api.example.com"`)
	if cmd.Kind != "set" {
		t.Fatalf("expected kind 'set', got %q", cmd.Kind)
	}
	if cmd.Key != "base_url" {
		t.Errorf("expected key base_url, got %q", cmd.Key)
	}
	if cmd.Value != `"https://api.example.com"` {
		t.Errorf("expected value, got %q", cmd.Value)
	}
}

func TestParseDSLLine_Scenario(t *testing.T) {
	cmd := parseDSLLine("SCENARIO api_test:")
	if cmd.Kind != "scenario" {
		t.Fatalf("expected kind 'scenario', got %q", cmd.Kind)
	}
	if cmd.Value != "api_test" {
		t.Errorf("expected scenario name, got %q", cmd.Value)
	}
}

func TestParseDSLLine_Assert(t *testing.T) {
	cmd := parseDSLLine("assert p99 < 200ms")
	if cmd.Kind != "assert" {
		t.Fatalf("expected kind 'assert', got %q", cmd.Kind)
	}
	if cmd.Value != "p99 < 200ms" {
		t.Errorf("expected assert expression, got %q", cmd.Value)
	}
}

func TestParseDSLLine_ThinkTime(t *testing.T) {
	cmd := parseDSLLine("think_time 200ms")
	if cmd.Kind != "think_time" {
		t.Fatalf("expected kind 'think_time', got %q", cmd.Kind)
	}
	if cmd.Value != "200ms" {
		t.Errorf("expected 200ms, got %q", cmd.Value)
	}
}

func TestParseDSLLine_Timeout(t *testing.T) {
	cmd := parseDSLLine("timeout 30s")
	if cmd.Kind != "timeout" {
		t.Fatalf("expected kind 'timeout', got %q", cmd.Kind)
	}
	if cmd.Value != "30s" {
		t.Errorf("expected 30s, got %q", cmd.Value)
	}
}

func TestParseDSLLine_Connections(t *testing.T) {
	cmd := parseDSLLine("connections 500")
	if cmd.Kind != "connections" {
		t.Fatalf("expected kind 'connections', got %q", cmd.Kind)
	}
	if cmd.Value != "500" {
		t.Errorf("expected 500, got %q", cmd.Value)
	}
}

func TestParseDSLLine_Echo(t *testing.T) {
	cmd := parseDSLLine("echo: running health check")
	if cmd.Kind != "echo" {
		t.Fatalf("expected kind 'echo', got %q", cmd.Kind)
	}
	if cmd.Value != "running health check" {
		t.Errorf("expected message, got %q", cmd.Value)
	}
}

func TestParseDSLLine_Wait(t *testing.T) {
	cmd := parseDSLLine("wait:3000")
	if cmd.Kind != "wait" {
		t.Fatalf("expected kind 'wait', got %q", cmd.Kind)
	}
	if cmd.Value != "3000" {
		t.Errorf("expected 3000, got %q", cmd.Value)
	}
}

func TestParseDSLLine_CommentReturnsEmpty(t *testing.T) {
	cmd := parseDSLLine("# this is a comment")
	if cmd.Kind != "" {
		t.Errorf("expected empty kind for comment, got %q", cmd.Kind)
	}
}

func TestParseDSLLine_EmptyLineReturnsEmpty(t *testing.T) {
	cmd := parseDSLLine("   ")
	if cmd.Kind != "" {
		t.Errorf("expected empty kind for blank line, got %q", cmd.Kind)
	}
}
