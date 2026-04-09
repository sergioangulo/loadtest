package main

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunner_ExecutesCorrectNumberOfRequests(t *testing.T) {
	var requestCount int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&requestCount, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 2, RPS: 5, Distribution: DistUniform},
		},
	}

	runner := NewRunner(config)
	runner.Run()

	total := atomic.LoadInt64(&requestCount)
	expected := int64(10)
	if total != expected {
		t.Errorf("expected %d requests, got %d", expected, total)
	}
}

func TestRunner_CollectsAllResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 1, RPS: 3, Distribution: DistUniform},
		},
	}

	runner := NewRunner(config)
	runner.Run()

	results := runner.Collector().Results()
	if len(results) != 3 {
		t.Errorf("expected 3 results, got %d", len(results))
	}
	for _, r := range results {
		if r.StatusCode != 200 {
			t.Errorf("expected status 200, got %d", r.StatusCode)
		}
	}
}

func TestRunner_UniformDistributionSpacesRequests(t *testing.T) {
	var timestamps []time.Time

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		timestamps = append(timestamps, time.Now())
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 1, RPS: 4, Distribution: DistUniform},
		},
	}

	runner := NewRunner(config)
	runner.Run()

	if len(timestamps) != 4 {
		t.Fatalf("expected 4 timestamps, got %d", len(timestamps))
	}

	for i := 1; i < len(timestamps); i++ {
		gap := timestamps[i].Sub(timestamps[i-1])
		expectedGap := 250 * time.Millisecond
		tolerance := 100 * time.Millisecond
		if gap < expectedGap-tolerance || gap > expectedGap+tolerance {
			t.Errorf("gap between request %d and %d was %v, expected ~%v", i-1, i, gap, expectedGap)
		}
	}
}

func TestRunner_WaitingCallbackReportsPendingCount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 2, RPS: 1, Distribution: DistUniform},
		},
	}

	runner := NewRunner(config)

	var waitingEvents []WaitingEvent
	var mu sync.Mutex
	runner.OnWaiting(func(e WaitingEvent) {
		mu.Lock()
		waitingEvents = append(waitingEvents, e)
		mu.Unlock()
	})

	runner.Run()

	mu.Lock()
	defer mu.Unlock()

	if len(waitingEvents) == 0 {
		t.Fatal("expected at least one waiting event")
	}
	if waitingEvents[0].Pending == 0 {
		t.Error("first waiting event should have pending > 0")
	}
	last := waitingEvents[len(waitingEvents)-1]
	if last.Pending != 0 {
		t.Errorf("last waiting event should have pending=0, got %d", last.Pending)
	}
}

func TestRunner_TimelineRespectedWithHighRPS(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 3, RPS: 5, Distribution: DistUniform},
		},
	}

	runner := NewRunner(config)
	start := time.Now()
	runner.Run()
	elapsed := time.Since(start)

	if elapsed < 2500*time.Millisecond {
		t.Errorf("test of 3 seconds completed in %v — timeline not respected", elapsed)
	}
}

func TestRunner_StopCancelsRemainingSeconds(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 5, RPS: 1, Distribution: DistUniform},
		},
	}

	runner := NewRunner(config)

	go func() {
		time.Sleep(2 * time.Second)
		runner.Stop()
	}()

	start := time.Now()
	runner.Run()
	elapsed := time.Since(start)

	if elapsed > 4*time.Second {
		t.Errorf("expected early stop around 2s, took %v", elapsed)
	}

	results := runner.Collector().Results()
	if len(results) >= 5 {
		t.Errorf("expected fewer than 5 results after stop, got %d", len(results))
	}
	if len(results) == 0 {
		t.Error("expected at least some results before stop")
	}
}

func TestRunner_SlowResponsesDoNotBlockTimeline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 3, RPS: 1, Distribution: DistUniform},
		},
	}

	runner := NewRunner(config)
	start := time.Now()
	runner.Run()
	elapsed := time.Since(start)

	maxAcceptable := 6 * time.Second
	if elapsed > maxAcceptable {
		t.Errorf("test took %v, expected < %v — slow responses are blocking the timeline", elapsed, maxAcceptable)
	}

	results := runner.Collector().Results()
	if len(results) != 3 {
		t.Errorf("expected 3 results, got %d", len(results))
	}
}

func TestRunner_ProgressCallbackReportsEachSecond(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 2, RPS: 1, Distribution: DistUniform},
		},
	}

	var events []ProgressEvent
	callback := func(e ProgressEvent) {
		events = append(events, e)
	}

	runner := NewRunner(config)
	runner.OnProgress(callback)
	runner.Run()

	if len(events) < 2 {
		t.Fatalf("expected at least 2 progress events, got %d", len(events))
	}
	if events[0].CurrentSecond != 0 {
		t.Errorf("first event should be second 0, got %d", events[0].CurrentSecond)
	}
	if events[len(events)-1].TotalSeconds != 2 {
		t.Errorf("expected TotalSeconds=2, got %d", events[len(events)-1].TotalSeconds)
	}
}

func TestRunner_MultiplePhases(t *testing.T) {
	var requestCount int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&requestCount, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 1, RPS: 2, Distribution: DistUniform},
			{FromSecond: 1, ToSecond: 2, RPS: 4, Distribution: DistUniform},
		},
	}

	runner := NewRunner(config)
	runner.Run()

	total := atomic.LoadInt64(&requestCount)
	expected := int64(6)
	if total != expected {
		t.Errorf("expected %d total requests, got %d", expected, total)
	}
}

func TestRunner_KillSkipsPendingRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(10 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 5, RPS: 2, Distribution: DistUniform},
		},
	}

	runner := NewRunner(config)

	go func() {
		time.Sleep(2 * time.Second)
		runner.Kill()
	}()

	start := time.Now()
	runner.Run()
	elapsed := time.Since(start)

	if elapsed > 4*time.Second {
		t.Errorf("Kill should return immediately without waiting for pending, took %v", elapsed)
	}

	if !runner.IsKilled() {
		t.Error("expected IsKilled() to be true after Kill()")
	}
}

func TestRunner_RampDistributionScalesRPS(t *testing.T) {
	var requestCount int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&requestCount, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 4, RPS: 2, RPSEnd: 8, Distribution: DistRamp},
		},
	}

	runner := NewRunner(config)
	runner.Run()

	total := atomic.LoadInt64(&requestCount)
	if total < 14 || total > 22 {
		t.Errorf("expected ~14-22 total requests for ramp 2->8 over 4s, got %d", total)
	}

	stats := runner.Collector().PerSecondStats()
	if len(stats) < 2 {
		t.Fatal("expected at least 2 second buckets")
	}
	firstRPS := stats[0].TotalRequests
	lastRPS := stats[len(stats)-1].TotalRequests
	if lastRPS <= firstRPS {
		t.Errorf("expected RPS to increase over time, first=%d last=%d", firstRPS, lastRPS)
	}
}
