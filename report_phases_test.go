package main

import (
	"strings"
	"testing"
	"time"
)

func TestBuildReportData_IncludesPhaseStats(t *testing.T) {
	collector := NewCollector()
	baseTime := time.Now()

	for i := 0; i < 10; i++ {
		collector.Add(RequestResult{
			Timestamp:  baseTime.Add(time.Duration(i) * time.Second),
			Latency:    100 * time.Millisecond,
			StatusCode: 200,
			PhaseIndex: 0,
			SecondIndex: i,
		})
	}
	for i := 0; i < 10; i++ {
		collector.Add(RequestResult{
			Timestamp:  baseTime.Add(time.Duration(10+i) * time.Second),
			Latency:    500 * time.Millisecond,
			StatusCode: 500,
			PhaseIndex: 1,
			SecondIndex: 10 + i,
			Error:      "server error",
			ErrorCategory: "http_500",
		})
	}

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "http://localhost/ping"},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 10, RPS: 1},
			{FromSecond: 10, ToSecond: 20, RPS: 1},
		},
	}

	data := BuildReportData(config, collector)

	if len(data.PhaseStats) != 2 {
		t.Fatalf("expected 2 phase stats, got %d", len(data.PhaseStats))
	}

	phase0 := data.PhaseStats[0]
	if phase0.TotalRequests != 10 {
		t.Errorf("phase 0: expected 10 requests, got %d", phase0.TotalRequests)
	}
	if phase0.ErrorCount != 0 {
		t.Errorf("phase 0: expected 0 errors, got %d", phase0.ErrorCount)
	}

	phase1 := data.PhaseStats[1]
	if phase1.TotalRequests != 10 {
		t.Errorf("phase 1: expected 10 requests, got %d", phase1.TotalRequests)
	}
	if phase1.ErrorCount != 10 {
		t.Errorf("phase 1: expected 10 errors, got %d", phase1.ErrorCount)
	}
}

func TestBuildReportData_PhaseStatsPercentiles(t *testing.T) {
	collector := NewCollector()
	baseTime := time.Now()

	latencies := []time.Duration{
		10 * time.Millisecond, 20 * time.Millisecond, 30 * time.Millisecond,
		40 * time.Millisecond, 50 * time.Millisecond, 60 * time.Millisecond,
		70 * time.Millisecond, 80 * time.Millisecond, 90 * time.Millisecond,
		100 * time.Millisecond,
	}
	for i, lat := range latencies {
		collector.Add(RequestResult{
			Timestamp:   baseTime.Add(time.Duration(i) * time.Second),
			Latency:     lat,
			StatusCode:  200,
			PhaseIndex:  0,
			SecondIndex: i,
		})
	}

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "http://localhost/ping"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 10, RPS: 1}},
	}

	data := BuildReportData(config, collector)

	phase := data.PhaseStats[0]
	if phase.P50Ms == 0 {
		t.Error("phase p50 should not be 0")
	}
	if phase.P99Ms == 0 {
		t.Error("phase p99 should not be 0")
	}
	if phase.MinMs > phase.MaxMs {
		t.Error("phase min should be <= max")
	}
}

func TestBuildReportData_PhaseStatsStatusCodes(t *testing.T) {
	collector := NewCollector()
	baseTime := time.Now()

	for i := 0; i < 5; i++ {
		collector.Add(RequestResult{
			Timestamp: baseTime.Add(time.Duration(i) * time.Second),
			Latency:   50 * time.Millisecond, StatusCode: 200, PhaseIndex: 0, SecondIndex: i,
		})
	}
	for i := 5; i < 8; i++ {
		collector.Add(RequestResult{
			Timestamp: baseTime.Add(time.Duration(i) * time.Second),
			Latency:   50 * time.Millisecond, StatusCode: 500, PhaseIndex: 0, SecondIndex: i,
			Error: "err", ErrorCategory: "http_500",
		})
	}

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "http://localhost/ping"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 10, RPS: 1}},
	}

	data := BuildReportData(config, collector)

	phase := data.PhaseStats[0]
	if phase.StatusCodes[200] != 5 {
		t.Errorf("expected 5 x 200, got %d", phase.StatusCodes[200])
	}
	if phase.StatusCodes[500] != 3 {
		t.Errorf("expected 3 x 500, got %d", phase.StatusCodes[500])
	}
}

func TestRenderReportHTML_ContainsPhaseSection(t *testing.T) {
	collector := NewCollector()
	baseTime := time.Now()

	for i := 0; i < 5; i++ {
		collector.Add(RequestResult{
			Timestamp: baseTime.Add(time.Duration(i) * time.Second),
			Latency:   100 * time.Millisecond, StatusCode: 200, PhaseIndex: 0, SecondIndex: i,
		})
	}
	for i := 5; i < 10; i++ {
		collector.Add(RequestResult{
			Timestamp: baseTime.Add(time.Duration(i) * time.Second),
			Latency:   200 * time.Millisecond, StatusCode: 200, PhaseIndex: 1, SecondIndex: i,
		})
	}

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "http://localhost/ping"},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 5, RPS: 1},
			{FromSecond: 5, ToSecond: 10, RPS: 2},
		},
	}

	data := BuildReportData(config, collector)
	html, err := RenderReportHTML(data)
	if err != nil {
		t.Fatalf("failed to render: %v", err)
	}

	requiredFragments := []string{
		"Results by Phase",
		"phase-card",
		"phase-metrics",
		"phaseLatChart",
		"phaseErrorChart",
	}
	for _, frag := range requiredFragments {
		if !strings.Contains(html, frag) {
			t.Errorf("report HTML missing fragment: %q", frag)
		}
	}
}
