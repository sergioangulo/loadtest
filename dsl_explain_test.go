package main

import (
	"strings"
	"testing"
)

func TestExplainDSL_ShowsRequestsAndPhases(t *testing.T) {
	script := `
set base: "https://api.example.com"

GET {base}/health
  header Authorization: Bearer tok
  expect_status 200

POST {base}/users
  body {"name":"test"}

phase 0-10s, rps:5, dist:uniform
phase 10-30s, rps:5-50, dist:ramp
timeout 30s
think_time 200ms
connections 500
assert p99 < 200ms
assert error_rate < 5.0
`
	output := ExplainDSL(script)

	assertContains(t, output, "GET https://api.example.com/health")
	assertContains(t, output, "POST https://api.example.com/users")
	assertContains(t, output, "Authorization")
	assertContains(t, output, "expect_status: 200")
	assertContains(t, output, "phase: 0-10s")
	assertContains(t, output, "rps: 5")
	assertContains(t, output, "ramp")
	assertContains(t, output, "timeout: 30s")
	assertContains(t, output, "think_time: 200ms")
	assertContains(t, output, "connections: 500")
	assertContains(t, output, "p99 < 200ms")
	assertContains(t, output, "error_rate < 5")
}

func TestExplainDSL_ShowsVariableResolution(t *testing.T) {
	script := `
set url: "https://test.com"
GET {url}/ping
phase 0-1s, rps:1, dist:uniform
`
	output := ExplainDSL(script)
	assertContains(t, output, "set url = \"https://test.com\"")
	assertContains(t, output, "GET https://test.com/ping")
}

func assertContains(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Errorf("expected output to contain %q, got:\n%s", needle, haystack)
	}
}
