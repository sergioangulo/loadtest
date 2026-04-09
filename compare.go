package main

type ComparisonResult struct {
	AvgLatencyDeltaPct float64 `json:"avg_latency_delta_pct"`
	P99DeltaPct        float64 `json:"p99_delta_pct"`
	ErrorRateDelta     float64 `json:"error_rate_delta"`
	RPSDeltaPct        float64 `json:"rps_delta_pct"`
}

func compareReports(baseline, current ReportData) ComparisonResult {
	baseAvgLat := parseDurationMs(baseline.AvgLatency)
	currAvgLat := parseDurationMs(current.AvgLatency)
	baseP99 := parseDurationMs(baseline.P99)
	currP99 := parseDurationMs(current.P99)

	return ComparisonResult{
		AvgLatencyDeltaPct: percentDelta(baseAvgLat, currAvgLat),
		P99DeltaPct:        percentDelta(baseP99, currP99),
		ErrorRateDelta:     current.ErrorRate - baseline.ErrorRate,
		RPSDeltaPct:        percentDelta(baseline.AvgRPS, current.AvgRPS),
	}
}

func percentDelta(base, current float64) float64 {
	if base == 0 {
		return 0
	}
	return ((current - base) / base) * 100
}
