package main

import (
	"testing"
	"time"
)

func TestEvaluateThresholds_PassesWhenWithinLimits(t *testing.T) {
	thresholds := Thresholds{
		MaxP99Ms:       500,
		MaxErrorRate:   10.0,
	}
	data := ReportData{
		P99:       "200ms",
		ErrorRate: 5.0,
	}
	failures := evaluateThresholds(thresholds, data)
	if len(failures) != 0 {
		t.Errorf("expected no failures, got %v", failures)
	}
}

func TestEvaluateThresholds_FailsOnHighP99(t *testing.T) {
	thresholds := Thresholds{
		MaxP99Ms: 100,
	}
	collector := NewCollector()
	collector.Add(RequestResult{Latency: 200 * time.Millisecond, StatusCode: 200})
	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "https://test.com"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 1, RPS: 1, Distribution: DistUniform}},
	}
	data := BuildReportData(config, collector)
	failures := evaluateThresholds(thresholds, data)
	if len(failures) == 0 {
		t.Error("expected p99 threshold failure")
	}
}

func TestEvaluateThresholds_FailsOnHighErrorRate(t *testing.T) {
	thresholds := Thresholds{
		MaxErrorRate: 5.0,
	}
	data := ReportData{
		P99:       "50ms",
		ErrorRate: 15.0,
	}
	failures := evaluateThresholds(thresholds, data)
	if len(failures) == 0 {
		t.Error("expected error rate threshold failure")
	}
}

func TestEvaluateThresholds_NoThresholdsAlwaysPasses(t *testing.T) {
	thresholds := Thresholds{}
	data := ReportData{
		P99:       "999ms",
		ErrorRate: 99.0,
	}
	failures := evaluateThresholds(thresholds, data)
	if len(failures) != 0 {
		t.Errorf("expected no failures with zero thresholds, got %v", failures)
	}
}
