package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"sort"
	"time"
)

type PhaseStatsData struct {
	Index         int            `json:"index"`
	RPS           int            `json:"rps"`
	DurationSec   int            `json:"duration_sec"`
	TotalRequests int            `json:"total_requests"`
	ErrorCount    int            `json:"error_count"`
	ErrorRate     float64        `json:"error_rate"`
	AvgMs         float64        `json:"avg_ms"`
	P50Ms         float64        `json:"p50_ms"`
	P75Ms         float64        `json:"p75_ms"`
	P90Ms         float64        `json:"p90_ms"`
	P95Ms         float64        `json:"p95_ms"`
	P99Ms         float64        `json:"p99_ms"`
	MinMs         float64        `json:"min_ms"`
	MaxMs         float64        `json:"max_ms"`
	StdDevMs      float64        `json:"stddev_ms"`
	StatusCodes   map[int]int    `json:"status_codes"`
}

type ReportData struct {
	GeneratedAt     string                           `json:"generated_at"`
	TargetURL       string                           `json:"target_url"`
	Method          string                           `json:"method"`
	TotalRequests   int                              `json:"total_requests"`
	TotalErrors     int                              `json:"total_errors"`
	ErrorRate       float64                          `json:"error_rate"`
	TotalDuration   string                           `json:"total_duration"`
	P50             string                           `json:"p50"`
	P90             string                           `json:"p90"`
	P95             string                           `json:"p95"`
	P99             string                           `json:"p99"`
	MinLatency      string                           `json:"min_latency"`
	MaxLatency      string                           `json:"max_latency"`
	AvgLatency      string                           `json:"avg_latency"`
	StatusCodes     map[int]int                      `json:"status_codes"`
	PerSecond       []SecondStats                    `json:"per_second"`
	Phases          []Phase                          `json:"phases"`
	PhaseStats      []PhaseStatsData                 `json:"phase_stats"`
	LatencyMs       []float64                        `json:"latency_ms"`
	SecondLabels    []int                            `json:"second_labels"`
	RPSPerSecond    []int                            `json:"rps_per_second"`
	ErrorsPerSec    []int                            `json:"errors_per_second"`
	AvgLatMs        []float64                        `json:"avg_lat_ms"`
	FirstErrorSec   int                              `json:"first_error_sec"`
	StatusLabels    []string                         `json:"status_labels"`
	StatusValues    []int                            `json:"status_values"`
	ErrorCategories   map[string]*ErrorCategorySummary   `json:"error_categories"`
	NetworkErrors     int                                `json:"network_errors"`
	AvgRPS            float64                            `json:"avg_rps"`
	AssertionFailures map[string]*StepAssertionSummary   `json:"assertion_failures,omitempty"`
	AssertStepLabels  []string                           `json:"assert_step_labels,omitempty"`
	AssertStepCounts  []int                              `json:"assert_step_counts,omitempty"`
}

func BuildReportData(config TestConfig, collector *Collector) ReportData {
	results := collector.Results()
	perSecond := collector.PerSecondStats()
	statusDist := collector.StatusCodeDistribution()

	totalErrors := 0
	var totalLatency time.Duration
	var minLat, maxLat time.Duration
	latencyMs := make([]float64, len(results))

	if len(results) > 0 {
		minLat = results[0].Latency
	}

	for i, r := range results {
		latencyMs[i] = float64(r.Latency.Microseconds()) / 1000.0
		totalLatency += r.Latency
		if isError(r) {
			totalErrors++
		}
		if r.Latency < minLat {
			minLat = r.Latency
		}
		if r.Latency > maxLat {
			maxLat = r.Latency
		}
	}

	avgLat := time.Duration(0)
	if len(results) > 0 {
		avgLat = totalLatency / time.Duration(len(results))
	}

	secondLabels := make([]int, len(perSecond))
	rpsPerSecond := make([]int, len(perSecond))
	errorsPerSec := make([]int, len(perSecond))
	avgLatMs := make([]float64, len(perSecond))
	firstErrorSec := -1

	for i, s := range perSecond {
		secondLabels[i] = s.SecondIndex
		rpsPerSecond[i] = s.TotalRequests
		errorsPerSec[i] = s.ErrorCount
		avgLatMs[i] = float64(s.AvgLatency.Microseconds()) / 1000.0
		if s.ErrorCount > 0 && firstErrorSec == -1 {
			firstErrorSec = s.SecondIndex
		}
	}

	statusLabels := make([]string, 0, len(statusDist))
	statusValues := make([]int, 0, len(statusDist))
	for code, count := range statusDist {
		label := fmt.Sprintf("%d", code)
		if code == 0 {
			label = "No Response"
		}
		statusLabels = append(statusLabels, label)
		statusValues = append(statusValues, count)
	}

	var totalDuration time.Duration
	if len(results) > 1 {
		totalDuration = results[len(results)-1].Timestamp.Sub(results[0].Timestamp) + results[len(results)-1].Latency
	}

	errorRate := 0.0
	if len(results) > 0 {
		errorRate = float64(totalErrors) / float64(len(results)) * 100
	}

	errorCategories := collector.ErrorCategoryDistribution()
	assertionFailures := collector.AssertionFailuresByStep()
	var assertStepLabels []string
	var assertStepCounts []int
	for step, summary := range assertionFailures {
		assertStepLabels = append(assertStepLabels, step)
		assertStepCounts = append(assertStepCounts, summary.Count)
	}
	networkErrors := 0
	for _, r := range results {
		if r.StatusCode == 0 && r.Error != "" {
			networkErrors++
		}
	}

	avgRPS := 0.0
	if totalDuration.Seconds() > 0 {
		avgRPS = float64(len(results)) / totalDuration.Seconds()
	}

	phaseStats := buildPhaseStats(results, config.Phases)

	return ReportData{
		GeneratedAt:     time.Now().Format(time.RFC3339),
		TargetURL:       config.Request.URL,
		Method:          config.Request.Method,
		TotalRequests:   len(results),
		TotalErrors:     totalErrors,
		ErrorRate:       errorRate,
		TotalDuration:   totalDuration.Round(time.Millisecond).String(),
		P50:             collector.Percentile(50).String(),
		P90:             collector.Percentile(90).String(),
		P95:             collector.Percentile(95).String(),
		P99:             collector.Percentile(99).String(),
		MinLatency:      minLat.String(),
		MaxLatency:      maxLat.String(),
		AvgLatency:      avgLat.Round(time.Microsecond).String(),
		StatusCodes:     statusDist,
		PerSecond:       perSecond,
		Phases:          config.Phases,
		PhaseStats:      phaseStats,
		LatencyMs:       latencyMs,
		SecondLabels:    secondLabels,
		RPSPerSecond:    rpsPerSecond,
		ErrorsPerSec:    errorsPerSec,
		AvgLatMs:        avgLatMs,
		FirstErrorSec:   firstErrorSec,
		StatusLabels:    statusLabels,
		StatusValues:    statusValues,
		ErrorCategories: errorCategories,
		NetworkErrors:     networkErrors,
		AvgRPS:            avgRPS,
		AssertionFailures: assertionFailures,
		AssertStepLabels:  assertStepLabels,
		AssertStepCounts:  assertStepCounts,
	}
}

func buildPhaseStats(results []RequestResult, phases []Phase) []PhaseStatsData {
	grouped := make(map[int][]RequestResult)
	for _, r := range results {
		grouped[r.PhaseIndex] = append(grouped[r.PhaseIndex], r)
	}

	stats := make([]PhaseStatsData, len(phases))
	for i, phase := range phases {
		phaseResults := grouped[i]
		stats[i] = computePhaseStats(i, phase, phaseResults)
	}
	return stats
}

func computePhaseStats(index int, phase Phase, results []RequestResult) PhaseStatsData {
	ps := PhaseStatsData{
		Index:       index,
		RPS:         phase.RPS,
		DurationSec: phase.ToSecond - phase.FromSecond,
		StatusCodes: make(map[int]int),
	}

	if len(results) == 0 {
		return ps
	}

	ps.TotalRequests = len(results)
	latencies := make([]float64, len(results))
	var totalMs float64

	for i, r := range results {
		ms := float64(r.Latency.Microseconds()) / 1000.0
		latencies[i] = ms
		totalMs += ms
		ps.StatusCodes[r.StatusCode]++
		if isError(r) {
			ps.ErrorCount++
		}
	}

	ps.ErrorRate = float64(ps.ErrorCount) / float64(ps.TotalRequests) * 100
	ps.AvgMs = totalMs / float64(ps.TotalRequests)

	sort.Float64s(latencies)
	ps.MinMs = latencies[0]
	ps.MaxMs = latencies[len(latencies)-1]
	ps.P50Ms = percentileFromSorted(latencies, 50)
	ps.P75Ms = percentileFromSorted(latencies, 75)
	ps.P90Ms = percentileFromSorted(latencies, 90)
	ps.P95Ms = percentileFromSorted(latencies, 95)
	ps.P99Ms = percentileFromSorted(latencies, 99)
	ps.StdDevMs = stddev(latencies, ps.AvgMs)

	return ps
}

func percentileFromSorted(sorted []float64, p int) float64 {
	idx := (p*len(sorted))/100 - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func stddev(values []float64, mean float64) float64 {
	if len(values) < 2 {
		return 0
	}
	var sumSq float64
	for _, v := range values {
		diff := v - mean
		sumSq += diff * diff
	}
	return math.Sqrt(sumSq / float64(len(values)))
}

func ExportReportJSON(data ReportData) ([]byte, error) {
	return json.MarshalIndent(data, "", "  ")
}

func RenderReportHTML(data ReportData) (string, error) {
	funcMap := template.FuncMap{
		"intToFloat": func(i int) float64 { return float64(i) },
		"mulFloat":   func(a, b float64) float64 { return a * b },
		"divFloat": func(a, b float64) float64 {
			if b == 0 {
				return 0
			}
			return a / b
		},
		"statusLabel": func(code int) string {
			if code == 0 {
				return "No Response"
			}
			return fmt.Sprintf("%d", code)
		},
		"add1": func(i int) int { return i + 1 },
		"fmtFloat": func(f float64) string { return fmt.Sprintf("%.1f", f) },
		"statusColor": func(code string) template.JS {
			if len(code) == 0 {
				return "'rgba(148,163,184,0.7)'"
			}
			switch code[0] {
			case '2':
				return "'rgba(74,222,128,0.7)'"
			case '3':
				return "'rgba(96,165,250,0.7)'"
			case '4':
				return "'rgba(251,191,36,0.7)'"
			case '5':
				return "'rgba(248,113,113,0.7)'"
			default:
				return "'rgba(148,163,184,0.7)'"
			}
		},
	}
	tmpl, err := template.New("report").Funcs(funcMap).Parse(reportTemplate)
	if err != nil {
		return "", fmt.Errorf("failed to parse report template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("failed to execute report template: %w", err)
	}
	return buf.String(), nil
}

const reportTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Load Test Report</title>
<script src="https://cdn.jsdelivr.net/npm/chart.js@4.4.1/dist/chart.umd.min.js"></script>
<style>
  * { margin: 0; padding: 0; box-sizing: border-box; }
  body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; background: #0f172a; color: #e2e8f0; line-height: 1.6; }
  .container { max-width: 1400px; margin: 0 auto; padding: 24px; }
  h1 { font-size: 28px; font-weight: 700; margin-bottom: 8px; color: #f8fafc; }
  h2 { font-size: 20px; font-weight: 600; margin: 32px 0 16px; color: #f1f5f9; border-bottom: 1px solid #334155; padding-bottom: 8px; }
  .subtitle { color: #94a3b8; font-size: 14px; margin-bottom: 24px; }
  .cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 16px; margin-bottom: 32px; }
  .card { background: #1e293b; border-radius: 12px; padding: 20px; border: 1px solid #334155; }
  .card-label { font-size: 12px; text-transform: uppercase; letter-spacing: 0.05em; color: #94a3b8; margin-bottom: 4px; }
  .card-value { font-size: 28px; font-weight: 700; color: #f8fafc; }
  .card-value.error { color: #f87171; }
  .card-value.success { color: #4ade80; }
  .card-value.warn { color: #fbbf24; }
  .chart-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 24px; margin-bottom: 32px; }
  .chart-box { background: #1e293b; border-radius: 12px; padding: 20px; border: 1px solid #334155; }
  .chart-box canvas { max-height: 300px; }
  .chart-box.full { grid-column: 1 / -1; }
  .hint { background: #1e293b; border-left: 4px solid #3b82f6; padding: 16px; border-radius: 0 8px 8px 0; margin: 16px 0; font-size: 14px; color: #94a3b8; }
  .hint strong { color: #60a5fa; }
  .hint.warning { border-left-color: #f59e0b; }
  .hint.warning strong { color: #fbbf24; }
  .hint.danger { border-left-color: #ef4444; }
  .hint.danger strong { color: #f87171; }
  table { width: 100%; border-collapse: collapse; margin-top: 8px; }
  th, td { padding: 10px 14px; text-align: right; font-size: 13px; border-bottom: 1px solid #1e293b; }
  th { background: #334155; color: #cbd5e1; font-weight: 600; text-transform: uppercase; letter-spacing: 0.03em; font-size: 11px; }
  td { background: #1e293b; }
  tr:hover td { background: #273548; }
  .phase-tag { display: inline-block; background: #3b82f6; color: white; font-size: 11px; padding: 2px 8px; border-radius: 4px; margin-right: 4px; }
  .config-block { background: #1e293b; border-radius: 12px; padding: 20px; border: 1px solid #334155; font-family: monospace; font-size: 13px; white-space: pre-wrap; word-break: break-all; color: #94a3b8; overflow-x: auto; }
  .phase-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(300px, 1fr)); gap: 20px; margin-bottom: 32px; }
  .phase-card { background: #1e293b; border-radius: 12px; padding: 20px; border: 1px solid #334155; }
  .phase-title { font-size: 15px; font-weight: 700; color: #f1f5f9; margin-bottom: 14px; border-bottom: 1px solid #334155; padding-bottom: 8px; }
  .phase-metrics { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; }
  .pm { display: flex; flex-direction: column; }
  .pm-label { font-size: 11px; text-transform: uppercase; color: #64748b; letter-spacing: 0.04em; }
  .pm-val { font-size: 16px; font-weight: 600; color: #f1f5f9; }
  @media (max-width: 768px) { .chart-grid, .phase-grid { grid-template-columns: 1fr; } .cards { grid-template-columns: 1fr 1fr; } }
</style>
</head>
<body>
<div class="container">
  <h1>&#x1f680; Load Test Report</h1>
  <div class="subtitle">Generated: {{.GeneratedAt}} &mdash; Target: <strong>{{.Method}} {{.TargetURL}}</strong></div>

  <h2>Summary</h2>
  <div class="cards">
    <div class="card"><div class="card-label">Total Requests</div><div class="card-value">{{.TotalRequests}}</div></div>
    <div class="card"><div class="card-label">Total Errors</div><div class="card-value{{if gt .TotalErrors 0}} error{{end}}">{{.TotalErrors}}</div></div>
    <div class="card"><div class="card-label">Error Rate</div><div class="card-value{{if gt .ErrorRate 5.0}} error{{else if gt .ErrorRate 0.0}} warn{{else}} success{{end}}">{{printf "%.1f" .ErrorRate}}%</div></div>
    <div class="card"><div class="card-label">Duration</div><div class="card-value">{{.TotalDuration}}</div></div>
  </div>

  <div class="cards">
    <div class="card"><div class="card-label">p50 Latency</div><div class="card-value">{{.P50}}</div></div>
    <div class="card"><div class="card-label">p90 Latency</div><div class="card-value">{{.P90}}</div></div>
    <div class="card"><div class="card-label">p95 Latency</div><div class="card-value warn">{{.P95}}</div></div>
    <div class="card"><div class="card-label">p99 Latency</div><div class="card-value error">{{.P99}}</div></div>
  </div>

  <div class="cards">
    <div class="card"><div class="card-label">Min Latency</div><div class="card-value success">{{.MinLatency}}</div></div>
    <div class="card"><div class="card-label">Max Latency</div><div class="card-value error">{{.MaxLatency}}</div></div>
    <div class="card"><div class="card-label">Avg Latency</div><div class="card-value">{{.AvgLatency}}</div></div>
    <div class="card"><div class="card-label">Avg RPS (actual)</div><div class="card-value">{{printf "%.1f" .AvgRPS}}</div></div>
    <div class="card"><div class="card-label">First Error At</div><div class="card-value{{if ge .FirstErrorSec 0}} warn{{end}}">{{if ge .FirstErrorSec 0}}second {{.FirstErrorSec}}{{else}}None{{end}}</div></div>
  </div>

  {{if ge .FirstErrorSec 0}}
  <div class="hint danger"><strong>Errors detected!</strong> First error appeared at second {{.FirstErrorSec}}. Check the per-second breakdown below for details.</div>
  {{else}}
  <div class="hint"><strong>All green!</strong> No errors were detected during this load test.</div>
  {{end}}

  {{if gt (len .PhaseStats) 0}}
  <h2>Results by Phase</h2>
  <div class="phase-grid">
    {{range .PhaseStats}}
    <div class="phase-card">
      <div class="phase-title">Phase {{add1 .Index}} &mdash; {{.RPS}} RPS &times; {{.DurationSec}}s</div>
      <div class="phase-metrics">
        <div class="pm"><span class="pm-label">Requests</span><span class="pm-val">{{.TotalRequests}}</span></div>
        <div class="pm"><span class="pm-label">Errors</span><span class="pm-val"{{if gt .ErrorCount 0}} style="color:#f87171"{{else}} style="color:#4ade80"{{end}}>{{.ErrorCount}} ({{fmtFloat .ErrorRate}}%)</span></div>
        <div class="pm"><span class="pm-label">p50</span><span class="pm-val">{{fmtFloat .P50Ms}}ms</span></div>
        <div class="pm"><span class="pm-label">p75</span><span class="pm-val">{{fmtFloat .P75Ms}}ms</span></div>
        <div class="pm"><span class="pm-label">p90</span><span class="pm-val">{{fmtFloat .P90Ms}}ms</span></div>
        <div class="pm"><span class="pm-label">p95</span><span class="pm-val" style="color:#fbbf24">{{fmtFloat .P95Ms}}ms</span></div>
        <div class="pm"><span class="pm-label">p99</span><span class="pm-val" style="color:#fb923c">{{fmtFloat .P99Ms}}ms</span></div>
        <div class="pm"><span class="pm-label">Min</span><span class="pm-val" style="color:#4ade80">{{fmtFloat .MinMs}}ms</span></div>
        <div class="pm"><span class="pm-label">Max</span><span class="pm-val" style="color:#f87171">{{fmtFloat .MaxMs}}ms</span></div>
        <div class="pm"><span class="pm-label">Avg</span><span class="pm-val">{{fmtFloat .AvgMs}}ms</span></div>
        <div class="pm"><span class="pm-label">StdDev</span><span class="pm-val">{{fmtFloat .StdDevMs}}ms</span></div>
      </div>
      <div style="margin-top:12px;font-size:12px;color:#94a3b8">Status codes: {{range $code, $count := .StatusCodes}}<span style="color:{{if ge $code 400}}#f87171{{else}}#4ade80{{end}}">{{$code}}: {{$count}}</span> {{end}}</div>
    </div>
    {{end}}
  </div>
  {{end}}

  <h2>Charts</h2>
  <div class="chart-grid">
    <div class="chart-box full">
      <canvas id="latencyChart"></canvas>
    </div>
    <div class="chart-box">
      <canvas id="rpsChart"></canvas>
    </div>
    <div class="chart-box">
      <canvas id="errorChart"></canvas>
    </div>
    <div class="chart-box">
      <canvas id="statusChart"></canvas>
    </div>
    <div class="chart-box">
      <canvas id="avgLatChart"></canvas>
    </div>
    {{if gt (len .PhaseStats) 1}}
    <div class="chart-box">
      <canvas id="phaseLatChart"></canvas>
    </div>
    <div class="chart-box">
      <canvas id="phaseErrorChart"></canvas>
    </div>
    {{end}}
    {{if gt (len .AssertionFailures) 0}}
    <div class="chart-box">
      <canvas id="assertionChart"></canvas>
    </div>
    {{end}}
  </div>

  <h2>Phases Configuration</h2>
  <table>
    <thead><tr><th>#</th><th>From (s)</th><th>To (s)</th><th>RPS</th><th>Distribution</th></tr></thead>
    <tbody>
    {{range $i, $p := .Phases}}
    <tr><td>{{$i}}</td><td>{{$p.FromSecond}}</td><td>{{$p.ToSecond}}</td><td>{{$p.RPS}}</td><td><span class="phase-tag">{{$p.Distribution}}</span></td></tr>
    {{end}}
    </tbody>
  </table>

  <h2>Per-Second Breakdown</h2>
  <table>
    <thead><tr><th>Second</th><th>Requests</th><th>Errors</th><th>Error %</th><th>Avg Latency</th><th>Min Latency</th><th>Max Latency</th></tr></thead>
    <tbody>
    {{range .PerSecond}}
    <tr>
      <td>{{.SecondIndex}}</td>
      <td>{{.TotalRequests}}</td>
      <td>{{.ErrorCount}}</td>
      <td>{{if gt .TotalRequests 0}}{{printf "%.1f" (divFloat (mulFloat (intToFloat .ErrorCount) 100.0) (intToFloat .TotalRequests))}}%{{else}}-{{end}}</td>
      <td>{{.AvgLatency}}</td>
      <td>{{.MinLatency}}</td>
      <td>{{.MaxLatency}}</td>
    </tr>
    {{end}}
    </tbody>
  </table>

  <h2>Status Code Distribution</h2>
  <table>
    <thead><tr><th>Status Code</th><th>Count</th><th>Percentage</th></tr></thead>
    <tbody>
    {{range $code, $count := .StatusCodes}}
    <tr><td{{if eq $code 0}} style="color:#f87171"{{end}}>{{statusLabel $code}}</td><td{{if eq $code 0}} style="color:#f87171"{{end}}>{{$count}}</td><td{{if eq $code 0}} style="color:#f87171"{{end}}>{{printf "%.1f" (divFloat (mulFloat (intToFloat $count) 100.0) (intToFloat $.TotalRequests))}}%</td></tr>
    {{end}}
    </tbody>
  </table>

  {{if gt (len .ErrorCategories) 0}}
  <h2>Error Analysis</h2>
  <div class="hint danger"><strong>{{.TotalErrors}} errors detected</strong> across {{len .ErrorCategories}} category(ies). Below is a breakdown by error type with sample details.</div>
  {{range $category, $summary := .ErrorCategories}}
  <div style="background:#1e293b;border-radius:12px;padding:20px;border:1px solid #334155;margin-bottom:16px;">
    <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:12px;">
      <span style="font-size:16px;font-weight:600;color:{{if eq $category "timeout"}}#fbbf24{{else if eq $category "connection_error"}}#f87171{{else if eq $category "http_error"}}#fb923c{{else}}#94a3b8{{end}}">{{$category}}</span>
      <span style="font-size:24px;font-weight:700;color:#f8fafc;">{{$summary.Count}} requests</span>
    </div>
    {{if gt (len $summary.SampleErrors) 0}}
    <div style="margin-bottom:8px;font-size:12px;text-transform:uppercase;color:#94a3b8;letter-spacing:0.05em;">Sample Error Messages</div>
    {{range $summary.SampleErrors}}
    <div class="config-block" style="margin-bottom:6px;font-size:12px;padding:10px;color:#f87171;">{{.}}</div>
    {{end}}
    {{end}}
    {{if gt (len $summary.SampleBodies) 0}}
    <div style="margin-top:12px;margin-bottom:8px;font-size:12px;text-transform:uppercase;color:#94a3b8;letter-spacing:0.05em;">Sample Response Bodies</div>
    {{range $summary.SampleBodies}}
    <div class="config-block" style="margin-bottom:6px;font-size:12px;padding:10px;color:#fb923c;">{{.}}</div>
    {{end}}
    {{end}}
  </div>
  {{end}}
  {{end}}

  {{if gt (len .AssertionFailures) 0}}
  <h2>Assertion Failures by Step</h2>
  <div class="hint danger"><strong>Assertion failures detected</strong> in {{len .AssertionFailures}} step(s). These indicate responses that did not match expected conditions.</div>
  <table>
    <thead><tr><th style="text-align:left">Step</th><th>Failures</th><th style="text-align:left">Sample Errors</th></tr></thead>
    <tbody>
    {{range $step, $summary := .AssertionFailures}}
    <tr>
      <td style="text-align:left;font-weight:600;color:#f87171">{{$step}}</td>
      <td>{{$summary.Count}}</td>
      <td style="text-align:left">
        {{range $summary.SampleErrors}}
        <div style="font-size:12px;color:#fb923c;margin-bottom:4px;">{{.}}</div>
        {{end}}
      </td>
    </tr>
    {{end}}
    </tbody>
  </table>
  {{end}}
</div>

<script>
const chartDefaults = { responsive: true, maintainAspectRatio: true };
const gridColor = '#334155';
const textColor = '#94a3b8';

Chart.defaults.color = textColor;
Chart.defaults.borderColor = gridColor;

new Chart(document.getElementById('latencyChart'), {
  type: 'scatter',
  data: { datasets: [{
    label: 'Latency (ms)',
    data: [{{range $i, $v := .LatencyMs}}{{if $i}},{{end}}{x:{{$i}},y:{{$v}}}{{end}}],
    backgroundColor: 'rgba(59,130,246,0.5)', pointRadius: 2
  }]},
  options: { ...chartDefaults, plugins: { title: { display: true, text: 'Request Latency Distribution (ms)', color: '#f1f5f9' }},
    scales: { x: { title: { display: true, text: 'Request #' }}, y: { title: { display: true, text: 'ms' }}}}
});

new Chart(document.getElementById('rpsChart'), {
  type: 'bar',
  data: { labels: [{{range $i, $v := .SecondLabels}}{{if $i}},{{end}}{{$v}}{{end}}],
    datasets: [{ label: 'RPS', data: [{{range $i, $v := .RPSPerSecond}}{{if $i}},{{end}}{{$v}}{{end}}], backgroundColor: 'rgba(59,130,246,0.7)' }]},
  options: { ...chartDefaults, plugins: { title: { display: true, text: 'Requests Per Second', color: '#f1f5f9' }},
    scales: { y: { beginAtZero: true }}}
});

new Chart(document.getElementById('errorChart'), {
  type: 'bar',
  data: { labels: [{{range $i, $v := .SecondLabels}}{{if $i}},{{end}}{{$v}}{{end}}],
    datasets: [{ label: 'Errors', data: [{{range $i, $v := .ErrorsPerSec}}{{if $i}},{{end}}{{$v}}{{end}}], backgroundColor: 'rgba(248,113,113,0.7)' }]},
  options: { ...chartDefaults, plugins: { title: { display: true, text: 'Errors Per Second', color: '#f1f5f9' }},
    scales: { y: { beginAtZero: true }}}
});

new Chart(document.getElementById('statusChart'), {
  type: 'doughnut',
  data: { labels: [{{range $i, $v := .StatusLabels}}{{if $i}},{{end}}'{{$v}}'{{end}}],
    datasets: [{ data: [{{range $i, $v := .StatusValues}}{{if $i}},{{end}}{{$v}}{{end}}],
      backgroundColor: [{{range $i, $v := .StatusLabels}}{{if $i}},{{end}}{{statusColor $v}}{{end}}] }]},
  options: { ...chartDefaults, plugins: { title: { display: true, text: 'Status Code Distribution', color: '#f1f5f9' }}}
});

new Chart(document.getElementById('avgLatChart'), {
  type: 'line',
  data: { labels: [{{range $i, $v := .SecondLabels}}{{if $i}},{{end}}{{$v}}{{end}}],
    datasets: [{ label: 'Avg Latency (ms)', data: [{{range $i, $v := .AvgLatMs}}{{if $i}},{{end}}{{$v}}{{end}}],
      borderColor: '#fbbf24', backgroundColor: 'rgba(251,191,36,0.1)', fill: true, tension: 0.3 }]},
  options: { ...chartDefaults, plugins: { title: { display: true, text: 'Average Latency Per Second (ms)', color: '#f1f5f9' }},
    scales: { y: { beginAtZero: true }}}
});

{{if gt (len .PhaseStats) 1}}
const phaseLabels = [{{range $i, $p := .PhaseStats}}{{if $i}},{{end}}"Phase {{add1 $p.Index}} ({{$p.RPS}} RPS)"{{end}}];
const phaseColors = ["rgba(59,130,246,0.7)","rgba(16,185,129,0.7)","rgba(245,158,11,0.7)","rgba(239,68,68,0.7)","rgba(168,85,247,0.7)","rgba(236,72,153,0.7)"];
const phaseBorder = ["#3b82f6","#10b981","#f59e0b","#ef4444","#a855f7","#ec4899"];

new Chart(document.getElementById('phaseLatChart'), {
  type: 'bar',
  data: {
    labels: phaseLabels,
    datasets: [
      { label:'Avg', data: [{{range $i, $p := .PhaseStats}}{{if $i}},{{end}}{{fmtFloat $p.AvgMs}}{{end}}], backgroundColor:'rgba(59,130,246,0.7)', borderColor:'#3b82f6', borderWidth:1 },
      { label:'p95', data: [{{range $i, $p := .PhaseStats}}{{if $i}},{{end}}{{fmtFloat $p.P95Ms}}{{end}}], backgroundColor:'rgba(245,158,11,0.7)', borderColor:'#f59e0b', borderWidth:1 },
      { label:'p99', data: [{{range $i, $p := .PhaseStats}}{{if $i}},{{end}}{{fmtFloat $p.P99Ms}}{{end}}], backgroundColor:'rgba(239,68,68,0.7)', borderColor:'#ef4444', borderWidth:1 },
    ]
  },
  options: { ...chartDefaults, plugins: { title: { display:true, text:'Latency by Phase (ms)', color:'#f1f5f9' } }, scales: { y: { beginAtZero:true, title: { display:true, text:'ms' } } } }
});

new Chart(document.getElementById('phaseErrorChart'), {
  type: 'bar',
  data: {
    labels: phaseLabels,
    datasets: [{ label:'Error Rate (%)', data: [{{range $i, $p := .PhaseStats}}{{if $i}},{{end}}{{fmtFloat $p.ErrorRate}}{{end}}],
      backgroundColor: phaseColors.slice(0, phaseLabels.length), borderColor: phaseBorder.slice(0, phaseLabels.length), borderWidth:1 }]
  },
  options: { ...chartDefaults, plugins: { title: { display:true, text:'Error Rate by Phase (%)', color:'#f1f5f9' } }, scales: { y: { beginAtZero:true, max:100, title: { display:true, text:'%' } } } }
});
{{end}}

{{if gt (len .AssertionFailures) 0}}
new Chart(document.getElementById('assertionChart'), {
  type: 'bar',
  data: { labels: [{{range $i, $v := .AssertStepLabels}}{{if $i}},{{end}}'{{$v}}'{{end}}],
    datasets: [{ label: 'Assertion Failures', data: [{{range $i, $v := .AssertStepCounts}}{{if $i}},{{end}}{{$v}}{{end}}], backgroundColor: 'rgba(248,113,113,0.7)' }]},
  options: { ...chartDefaults, indexAxis: 'y', plugins: { title: { display: true, text: 'Assertion Failures by Process Step', color: '#f1f5f9' }},
    scales: { x: { beginAtZero: true }}}
});
{{end}}
</script>
</body>
</html>`
