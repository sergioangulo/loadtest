package main

import (
	"fmt"
	"strings"
	"time"
)

type Thresholds struct {
	MaxP99Ms     float64 `json:"max_p99_ms"`
	MaxErrorRate float64 `json:"max_error_rate"`
}

func evaluateThresholds(thresholds Thresholds, data ReportData) []string {
	var failures []string

	if thresholds.MaxP99Ms > 0 {
		p99Ms := parseDurationMs(data.P99)
		if p99Ms > thresholds.MaxP99Ms {
			failures = append(failures, fmt.Sprintf("p99 latency %.1fms exceeds threshold %.1fms", p99Ms, thresholds.MaxP99Ms))
		}
	}

	if thresholds.MaxErrorRate > 0 && data.ErrorRate > thresholds.MaxErrorRate {
		failures = append(failures, fmt.Sprintf("error rate %.1f%% exceeds threshold %.1f%%", data.ErrorRate, thresholds.MaxErrorRate))
	}

	return failures
}

func parseDurationMs(durationStr string) float64 {
	durationStr = strings.TrimSpace(durationStr)
	d, err := time.ParseDuration(durationStr)
	if err != nil {
		return 0
	}
	return float64(d.Microseconds()) / 1000.0
}
