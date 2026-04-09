package main

import (
	"testing"
)

func TestCompareReports_DetectsRegression(t *testing.T) {
	baseline := ReportData{
		TotalRequests: 100,
		ErrorRate:     2.0,
		AvgLatency:    "50ms",
		P99:           "100ms",
		AvgRPS:        10.0,
	}
	current := ReportData{
		TotalRequests: 100,
		ErrorRate:     8.0,
		AvgLatency:    "120ms",
		P99:           "300ms",
		AvgRPS:        10.0,
	}
	comparison := compareReports(baseline, current)
	if comparison.AvgLatencyDeltaPct <= 0 {
		t.Errorf("expected positive latency delta, got %.1f", comparison.AvgLatencyDeltaPct)
	}
	if comparison.ErrorRateDelta <= 0 {
		t.Errorf("expected positive error rate delta, got %.1f", comparison.ErrorRateDelta)
	}
	if comparison.P99DeltaPct <= 0 {
		t.Errorf("expected positive p99 delta, got %.1f", comparison.P99DeltaPct)
	}
}

func TestCompareReports_DetectsImprovement(t *testing.T) {
	baseline := ReportData{
		TotalRequests: 100,
		ErrorRate:     10.0,
		AvgLatency:    "200ms",
		P99:           "500ms",
		AvgRPS:        5.0,
	}
	current := ReportData{
		TotalRequests: 100,
		ErrorRate:     2.0,
		AvgLatency:    "50ms",
		P99:           "100ms",
		AvgRPS:        15.0,
	}
	comparison := compareReports(baseline, current)
	if comparison.AvgLatencyDeltaPct >= 0 {
		t.Errorf("expected negative latency delta, got %.1f", comparison.AvgLatencyDeltaPct)
	}
	if comparison.ErrorRateDelta >= 0 {
		t.Errorf("expected negative error rate delta, got %.1f", comparison.ErrorRateDelta)
	}
	if comparison.RPSDeltaPct <= 0 {
		t.Errorf("expected positive RPS delta (improvement), got %.1f", comparison.RPSDeltaPct)
	}
}
