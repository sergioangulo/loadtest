package main

import (
	"testing"
	"time"
)

func TestCollector_AddAndCount(t *testing.T) {
	collector := NewCollector()
	collector.Add(RequestResult{Latency: 100 * time.Millisecond, StatusCode: 200})
	collector.Add(RequestResult{Latency: 200 * time.Millisecond, StatusCode: 200})
	collector.Add(RequestResult{Latency: 300 * time.Millisecond, StatusCode: 500})

	if collector.TotalRequests() != 3 {
		t.Errorf("expected 3 total requests, got %d", collector.TotalRequests())
	}
}

func TestCollector_ErrorRate(t *testing.T) {
	collector := NewCollector()
	collector.Add(RequestResult{Latency: 10 * time.Millisecond, StatusCode: 200})
	collector.Add(RequestResult{Latency: 10 * time.Millisecond, StatusCode: 500})
	collector.Add(RequestResult{Latency: 10 * time.Millisecond, Error: "connection refused"})
	collector.Add(RequestResult{Latency: 10 * time.Millisecond, StatusCode: 200})

	rate := collector.ErrorRate()
	expected := 0.5
	if rate != expected {
		t.Errorf("expected error rate %.2f, got %.2f", expected, rate)
	}
}

func TestCollector_Percentiles(t *testing.T) {
	collector := NewCollector()
	for i := 1; i <= 100; i++ {
		collector.Add(RequestResult{
			Latency:    time.Duration(i) * time.Millisecond,
			StatusCode: 200,
		})
	}

	p50 := collector.Percentile(50)
	p90 := collector.Percentile(90)
	p95 := collector.Percentile(95)
	p99 := collector.Percentile(99)

	if p50 != 50*time.Millisecond {
		t.Errorf("expected p50=50ms, got %v", p50)
	}
	if p90 != 90*time.Millisecond {
		t.Errorf("expected p90=90ms, got %v", p90)
	}
	if p95 != 95*time.Millisecond {
		t.Errorf("expected p95=95ms, got %v", p95)
	}
	if p99 != 99*time.Millisecond {
		t.Errorf("expected p99=99ms, got %v", p99)
	}
}

func TestCollector_StatusCodeDistribution(t *testing.T) {
	collector := NewCollector()
	collector.Add(RequestResult{StatusCode: 200})
	collector.Add(RequestResult{StatusCode: 200})
	collector.Add(RequestResult{StatusCode: 200})
	collector.Add(RequestResult{StatusCode: 500})
	collector.Add(RequestResult{StatusCode: 429})
	collector.Add(RequestResult{StatusCode: 0, Error: "timeout"})
	collector.Add(RequestResult{StatusCode: 0, Error: "connection refused"})

	dist := collector.StatusCodeDistribution()
	if dist[200] != 3 {
		t.Errorf("expected 3 for status 200, got %d", dist[200])
	}
	if dist[500] != 1 {
		t.Errorf("expected 1 for status 500, got %d", dist[500])
	}
	if dist[429] != 1 {
		t.Errorf("expected 1 for status 429, got %d", dist[429])
	}
	if dist[0] != 2 {
		t.Errorf("expected 2 for status 0 (no response), got %d", dist[0])
	}
}

func TestCollector_ErrorCategoryDistribution(t *testing.T) {
	collector := NewCollector()
	collector.Add(RequestResult{StatusCode: 200})
	collector.Add(RequestResult{StatusCode: 200})
	collector.Add(RequestResult{StatusCode: 500, ErrorCategory: "http_error", ResponseBody: "db timeout"})
	collector.Add(RequestResult{StatusCode: 502, ErrorCategory: "http_error", ResponseBody: "bad gateway"})
	collector.Add(RequestResult{Error: "context deadline exceeded", ErrorCategory: "timeout"})
	collector.Add(RequestResult{Error: "dial tcp: connection refused", ErrorCategory: "connection_error"})

	dist := collector.ErrorCategoryDistribution()

	if dist["http_error"].Count != 2 {
		t.Errorf("expected 2 http_error, got %d", dist["http_error"].Count)
	}
	if dist["timeout"].Count != 1 {
		t.Errorf("expected 1 timeout, got %d", dist["timeout"].Count)
	}
	if dist["connection_error"].Count != 1 {
		t.Errorf("expected 1 connection_error, got %d", dist["connection_error"].Count)
	}
	if len(dist["http_error"].SampleBodies) == 0 {
		t.Error("expected sample bodies for http_error")
	}
}

func TestCollectorAssertionFailuresByStep(t *testing.T) {
	collector := NewCollector()
	collector.Add(RequestResult{
		StepLabel:         "login_flow/step-1",
		ErrorCategory:     "assertion_error",
		Error:             "assertion failed: status expected \"200\", got \"500\"",
		AssertionFailures: []string{"assertion failed: status expected \"200\", got \"500\""},
	})
	collector.Add(RequestResult{
		StepLabel:         "login_flow/step-1",
		ErrorCategory:     "assertion_error",
		Error:             "assertion failed: body expected to contain \"ok\"",
		AssertionFailures: []string{"assertion failed: body expected to contain \"ok\""},
	})
	collector.Add(RequestResult{
		StepLabel:  "login_flow/step-2",
		StatusCode: 200,
	})

	failures := collector.AssertionFailuresByStep()

	if len(failures) != 1 {
		t.Fatalf("expected 1 step with failures, got %d", len(failures))
	}
	stepFailures, exists := failures["login_flow/step-1"]
	if !exists {
		t.Fatal("expected failures for login_flow/step-1")
	}
	if stepFailures.Count != 2 {
		t.Errorf("expected 2 failures, got %d", stepFailures.Count)
	}
}

func TestCollector_PerSecondStats(t *testing.T) {
	collector := NewCollector()
	collector.Add(RequestResult{SecondIndex: 0, Latency: 10 * time.Millisecond, StatusCode: 200})
	collector.Add(RequestResult{SecondIndex: 0, Latency: 20 * time.Millisecond, StatusCode: 200})
	collector.Add(RequestResult{SecondIndex: 1, Latency: 30 * time.Millisecond, StatusCode: 500})
	collector.Add(RequestResult{SecondIndex: 1, Latency: 40 * time.Millisecond, StatusCode: 200})
	collector.Add(RequestResult{SecondIndex: 2, Latency: 50 * time.Millisecond, Error: "timeout"})

	stats := collector.PerSecondStats()

	if len(stats) != 3 {
		t.Fatalf("expected 3 second buckets, got %d", len(stats))
	}
	if stats[0].TotalRequests != 2 {
		t.Errorf("second 0: expected 2 requests, got %d", stats[0].TotalRequests)
	}
	if stats[0].ErrorCount != 0 {
		t.Errorf("second 0: expected 0 errors, got %d", stats[0].ErrorCount)
	}
	if stats[1].ErrorCount != 1 {
		t.Errorf("second 1: expected 1 error, got %d", stats[1].ErrorCount)
	}
	if stats[2].ErrorCount != 1 {
		t.Errorf("second 2: expected 1 error, got %d", stats[2].ErrorCount)
	}
}
