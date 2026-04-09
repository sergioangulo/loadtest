package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestRunnerProcess_ExecutesAllStepsPerIteration(t *testing.T) {
	var step1Calls, step2Calls int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/step1") {
			atomic.AddInt64(&step1Calls, 1)
		} else if strings.HasPrefix(r.URL.Path, "/step2") {
			atomic.AddInt64(&step2Calls, 1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Process: &ProcessConfig{
			Name: "two_step_flow",
			Steps: []ProcessStep{
				{Request: RequestConfig{Method: "GET", URL: server.URL + "/step1"}},
				{Request: RequestConfig{Method: "GET", URL: server.URL + "/step2"}},
			},
		},
		Phases: []Phase{{FromSecond: 0, ToSecond: 1, RPS: 3, Distribution: DistUniform}},
	}

	runner := NewRunner(config)
	runner.Run()

	s1 := atomic.LoadInt64(&step1Calls)
	s2 := atomic.LoadInt64(&step2Calls)
	if s1 != 3 {
		t.Errorf("expected 3 step1 calls, got %d", s1)
	}
	if s2 != 3 {
		t.Errorf("expected 3 step2 calls, got %d", s2)
	}
}

func TestRunnerProcess_ResolvesDataVariables(t *testing.T) {
	var mu sync.Mutex
	receivedBodies := make([]string, 0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 256)
		n, _ := r.Body.Read(body)
		mu.Lock()
		receivedBodies = append(receivedBodies, string(body[:n]))
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	ds, _ := NewDataSourceFromCSV("name\nalice\nbob\n")
	config := TestConfig{
		Process: &ProcessConfig{
			Name: "with_data",
			Steps: []ProcessStep{
				{Request: RequestConfig{Method: "POST", URL: server.URL + "/create", Body: `{"name":"{name}"}`}},
			},
		},
		DataSource: ds,
		Phases:     []Phase{{FromSecond: 0, ToSecond: 1, RPS: 2, Distribution: DistUniform}},
	}

	runner := NewRunner(config)
	runner.Run()

	mu.Lock()
	defer mu.Unlock()
	if len(receivedBodies) != 2 {
		t.Fatalf("expected 2 calls, got %d", len(receivedBodies))
	}
	hasAlice := false
	hasBob := false
	for _, b := range receivedBodies {
		if strings.Contains(b, "alice") {
			hasAlice = true
		}
		if strings.Contains(b, "bob") {
			hasBob = true
		}
	}
	if !hasAlice || !hasBob {
		t.Errorf("expected both alice and bob in bodies, got %v", receivedBodies)
	}
}

func TestRunnerProcess_BackcompatSingleRequest(t *testing.T) {
	var callCount int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&callCount, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: server.URL + "/health"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 1, RPS: 2, Distribution: DistUniform}},
	}

	runner := NewRunner(config)
	runner.Run()

	if atomic.LoadInt64(&callCount) != 2 {
		t.Errorf("expected 2 calls (backcompat), got %d", callCount)
	}
}
