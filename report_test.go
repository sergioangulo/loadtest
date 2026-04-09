package main

import (
	"strings"
	"testing"
	"time"
)

func TestGenerateReport_ContainsKeyElements(t *testing.T) {
	collector := NewCollector()
	for i := 0; i < 20; i++ {
		result := RequestResult{
			Timestamp:   time.Now(),
			Latency:     time.Duration(10+i) * time.Millisecond,
			StatusCode:  200,
			PhaseIndex:  0,
			SecondIndex: i / 10,
		}
		if i%5 == 0 {
			result.StatusCode = 500
			result.ErrorCategory = "http_error"
			result.ResponseBody = "internal error"
		}
		if i == 3 {
			result.StatusCode = 0
			result.Error = "context deadline exceeded"
			result.ErrorCategory = "timeout"
		}
		collector.Add(result)
	}

	config := TestConfig{
		Request: RequestConfig{Method: "POST", URL: "https://example.com/api"},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 2, RPS: 10, Distribution: DistUniform},
		},
	}

	reportData := BuildReportData(config, collector)
	html, err := RenderReportHTML(reportData)
	if err != nil {
		t.Fatalf("unexpected error rendering report: %v", err)
	}

	requiredFragments := []string{
		"<html",
		"chart.js",
		"Total Requests",
		"Error Rate",
		"p50",
		"p90",
		"p95",
		"p99",
		"Status Code",
		"Latency",
		"https://example.com/api",
		"Error Analysis",
		"http_error",
		"timeout",
		"internal error",
		"No Response",
	}

	for _, fragment := range requiredFragments {
		if !strings.Contains(html, fragment) {
			t.Errorf("report HTML missing expected fragment: %q", fragment)
		}
	}
}

func TestBuildReportDataIncludesAssertionFailures(t *testing.T) {
	collector := NewCollector()
	collector.Add(RequestResult{
		Latency:           100 * time.Millisecond,
		StatusCode:        302,
		StepLabel:         "flow/step-1",
		ErrorCategory:     "assertion_error",
		Error:             "assertion failed: header expected to contain \"premium\"",
		AssertionFailures: []string{"assertion failed: header expected to contain \"premium\""},
		SecondIndex:       0,
	})
	collector.Add(RequestResult{
		Latency:    50 * time.Millisecond,
		StatusCode: 200,
		StepLabel:  "flow/step-2",
	})

	config := TestConfig{
		Process: &ProcessConfig{Name: "flow", Steps: []ProcessStep{
			{Request: RequestConfig{Method: "GET", URL: "https://example.com/a"}},
			{Request: RequestConfig{Method: "GET", URL: "https://example.com/b"}},
		}},
		Phases: []Phase{{FromSecond: 0, ToSecond: 1, RPS: 1, Distribution: DistUniform}},
	}

	data := BuildReportData(config, collector)

	if len(data.AssertionFailures) != 1 {
		t.Fatalf("expected 1 step with assertion failures, got %d", len(data.AssertionFailures))
	}
	if _, exists := data.AssertionFailures["flow/step-1"]; !exists {
		t.Error("expected assertion failures for flow/step-1")
	}
}

func TestReportHTMLContainsAssertionFailuresSection(t *testing.T) {
	collector := NewCollector()
	collector.Add(RequestResult{
		Latency:           100 * time.Millisecond,
		StatusCode:        302,
		StepLabel:         "flow/step-1",
		ErrorCategory:     "assertion_error",
		Error:             "assertion failed: status expected \"200\", got \"302\"",
		AssertionFailures: []string{"assertion failed: status expected \"200\", got \"302\""},
		SecondIndex:       0,
	})

	config := TestConfig{
		Process: &ProcessConfig{Name: "flow", Steps: []ProcessStep{
			{Request: RequestConfig{Method: "GET", URL: "https://example.com/a"}},
		}},
		Phases: []Phase{{FromSecond: 0, ToSecond: 1, RPS: 1, Distribution: DistUniform}},
	}

	data := BuildReportData(config, collector)
	html, err := RenderReportHTML(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	requiredFragments := []string{
		"Assertion Failures",
		"flow/step-1",
		"assertion failed",
	}
	for _, fragment := range requiredFragments {
		if !strings.Contains(html, fragment) {
			t.Errorf("report HTML missing expected fragment: %q", fragment)
		}
	}
}

func TestExportReportJSON_ValidJSON(t *testing.T) {
	collector := NewCollector()
	collector.Add(RequestResult{Latency: 100 * time.Millisecond, StatusCode: 200, SecondIndex: 0})
	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "https://test.com"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 1, RPS: 1, Distribution: DistUniform}},
	}
	data := BuildReportData(config, collector)
	jsonBytes, err := ExportReportJSON(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(jsonBytes) == 0 {
		t.Fatal("expected non-empty JSON output")
	}
	if !strings.Contains(string(jsonBytes), `"total_requests": 1`) {
		t.Error("expected total_requests in JSON output")
	}
}

func TestBuildReportData_CalculatesCorrectStats(t *testing.T) {
	collector := NewCollector()
	collector.Add(RequestResult{Latency: 100 * time.Millisecond, StatusCode: 200, SecondIndex: 0})
	collector.Add(RequestResult{Latency: 200 * time.Millisecond, StatusCode: 200, SecondIndex: 0})
	collector.Add(RequestResult{Latency: 300 * time.Millisecond, StatusCode: 500, SecondIndex: 1})

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "https://test.com"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 2, RPS: 2, Distribution: DistUniform}},
	}

	data := BuildReportData(config, collector)

	if data.TotalRequests != 3 {
		t.Errorf("expected 3 total requests, got %d", data.TotalRequests)
	}
	if data.TotalErrors != 1 {
		t.Errorf("expected 1 error, got %d", data.TotalErrors)
	}
	if len(data.PerSecond) != 2 {
		t.Errorf("expected 2 second buckets, got %d", len(data.PerSecond))
	}
	if len(data.StatusCodes) == 0 {
		t.Error("expected status code distribution to be populated")
	}
	if data.AvgRPS <= 0 {
		t.Error("expected AvgRPS > 0")
	}
}
