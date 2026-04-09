package main

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestExecuteProcess_RunsAllSteps(t *testing.T) {
	var callCount int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&callCount, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	executor := NewExecutor(&http.Client{})
	process := ProcessConfig{
		Name: "two_steps",
		Steps: []ProcessStep{
			{Request: RequestConfig{Method: "GET", URL: server.URL + "/step1"}},
			{Request: RequestConfig{Method: "GET", URL: server.URL + "/step2"}},
		},
	}

	results := executor.ExecuteProcess(process, 0, 0)

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if results[0].StatusCode != 200 {
		t.Errorf("step1: expected 200, got %d", results[0].StatusCode)
	}
	if results[1].StatusCode != 200 {
		t.Errorf("step2: expected 200, got %d", results[1].StatusCode)
	}
	if atomic.LoadInt64(&callCount) != 2 {
		t.Errorf("expected 2 HTTP calls, got %d", callCount)
	}
}

func TestExecuteProcess_StopsOnFailure(t *testing.T) {
	var callCount int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt64(&callCount, 1)
		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	executor := NewExecutor(&http.Client{})
	process := ProcessConfig{
		Name: "fail_fast",
		Steps: []ProcessStep{
			{Request: RequestConfig{Method: "GET", URL: server.URL + "/fail", ExpectedStatus: 200}},
			{Request: RequestConfig{Method: "GET", URL: server.URL + "/never_reached"}},
		},
	}

	results := executor.ExecuteProcess(process, 0, 0)

	if len(results) != 1 {
		t.Fatalf("expected 1 result (stopped on failure), got %d", len(results))
	}
	if results[0].Error == "" {
		t.Error("expected error on first step")
	}
	if atomic.LoadInt64(&callCount) != 1 {
		t.Errorf("expected only 1 HTTP call (fail fast), got %d", callCount)
	}
}

func TestExecuteProcess_WaitsBetweenSteps(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	executor := NewExecutor(&http.Client{})
	process := ProcessConfig{
		Name: "with_wait",
		Steps: []ProcessStep{
			{Request: RequestConfig{Method: "GET", URL: server.URL + "/step1"}},
			{WaitMs: 100},
			{Request: RequestConfig{Method: "GET", URL: server.URL + "/step2"}},
		},
	}

	start := time.Now()
	results := executor.ExecuteProcess(process, 0, 0)
	elapsed := time.Since(start)

	if len(results) != 2 {
		t.Fatalf("expected 2 results (wait steps produce no result), got %d", len(results))
	}
	if elapsed < 80*time.Millisecond {
		t.Errorf("expected at least ~100ms delay, got %v", elapsed)
	}
}

func TestExecuteProcess_EchoStepSkipsHTTP(t *testing.T) {
	var callCount int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&callCount, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	executor := NewExecutor(&http.Client{})
	process := ProcessConfig{
		Name: "with_echo",
		Steps: []ProcessStep{
			{Request: RequestConfig{Method: "GET", URL: server.URL + "/step1"}},
			{Echo: "validating response..."},
			{Request: RequestConfig{Method: "GET", URL: server.URL + "/step2"}},
		},
	}

	results := executor.ExecuteProcess(process, 0, 0)

	if len(results) != 2 {
		t.Fatalf("expected 2 results (echo is not an HTTP call), got %d", len(results))
	}
	if atomic.LoadInt64(&callCount) != 2 {
		t.Errorf("expected 2 HTTP calls, got %d", callCount)
	}
}

func TestExecuteProcess_CollectsAssertionFailures(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://cdn.example.com/image/default.jpg")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()

	executor := NewExecutor(&http.Client{})
	process := ProcessConfig{
		Name: "check_redirect",
		Steps: []ProcessStep{
			{Request: RequestConfig{
				Method:     "GET",
				URL:        server.URL + "/resource",
				NoRedirect: true,
				Assertions: []Assertion{
					{Source: "status", Op: "eq", Value: "302"},
					{Source: "header:Location", Op: "contains", Value: "premium_theme"},
					{Source: "header:Location", Op: "not_contains", Value: "default"},
				},
			}},
		},
	}

	results := executor.ExecuteProcess(process, 0, 0)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if len(results[0].AssertionFailures) != 2 {
		t.Fatalf("expected 2 assertion failures, got %d: %v", len(results[0].AssertionFailures), results[0].AssertionFailures)
	}
}

func TestExecuteProcess_SetsStepLabel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	executor := NewExecutor(&http.Client{})
	process := ProcessConfig{
		Name: "login_flow",
		Steps: []ProcessStep{
			{Request: RequestConfig{Method: "POST", URL: server.URL + "/login"}},
			{Request: RequestConfig{Method: "GET", URL: server.URL + "/profile"}},
		},
	}

	results := executor.ExecuteProcess(process, 0, 0)

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if results[0].StepLabel != "login_flow/step-1" {
		t.Errorf("expected step label 'login_flow/step-1', got %q", results[0].StepLabel)
	}
	if results[1].StepLabel != "login_flow/step-2" {
		t.Errorf("expected step label 'login_flow/step-2', got %q", results[1].StepLabel)
	}
}

func TestExecuteProcess_ResolvesVariables(t *testing.T) {
	var receivedPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	executor := NewExecutor(&http.Client{})
	process := ProcessConfig{
		Name: "with_vars",
		Steps: []ProcessStep{
			{Request: RequestConfig{Method: "GET", URL: server.URL + "/{id}"}},
		},
	}

	vars := map[string]string{"id": "42"}
	resolved := process.ResolveWith(vars)
	results := executor.ExecuteProcess(resolved, 0, 0)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if receivedPath != "/42" {
		t.Errorf("expected /42, got %s", receivedPath)
	}
}
