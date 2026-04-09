package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestExecuteRequest_SendsCorrectMethodAndHeaders(t *testing.T) {
	var receivedMethod string
	var receivedHeaders http.Header
	var receivedBody string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedMethod = r.Method
		receivedHeaders = r.Header
		bodyBytes, _ := io.ReadAll(r.Body)
		receivedBody = string(bodyBytes)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	reqConfig := RequestConfig{
		Method: "POST",
		URL:    server.URL,
		Headers: []Header{
			{Key: "Content-Type", Value: "application/json"},
			{Key: "X-Custom", Value: "test-value"},
		},
		Body: `{"name":"load-test"}`,
	}

	executor := NewExecutor(&http.Client{})
	result := executor.Execute(reqConfig, 0, 0)

	if result.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", result.StatusCode)
	}
	if result.Error != "" {
		t.Errorf("unexpected error: %s", result.Error)
	}
	if result.Latency <= 0 {
		t.Error("expected positive latency")
	}
	if receivedMethod != "POST" {
		t.Errorf("expected POST, got %s", receivedMethod)
	}
	if receivedHeaders.Get("Content-Type") != "application/json" {
		t.Errorf("expected Content-Type header, got %s", receivedHeaders.Get("Content-Type"))
	}
	if receivedHeaders.Get("X-Custom") != "test-value" {
		t.Errorf("expected X-Custom header, got %s", receivedHeaders.Get("X-Custom"))
	}
	if receivedBody != `{"name":"load-test"}` {
		t.Errorf("unexpected body: %s", receivedBody)
	}
}

func TestExecuteRequest_CapturesNon200StatusAndBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal server error: database timeout"))
	}))
	defer server.Close()

	reqConfig := RequestConfig{
		Method: "GET",
		URL:    server.URL,
	}

	executor := NewExecutor(&http.Client{})
	result := executor.Execute(reqConfig, 1, 5)

	if result.StatusCode != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", result.StatusCode)
	}
	if result.ResponseBody == "" {
		t.Error("expected response body to be captured for error status")
	}
	if result.ErrorCategory != "http_error" {
		t.Errorf("expected error category 'http_error', got %q", result.ErrorCategory)
	}
}

func TestExecuteRequest_ValidationFailsOnUnexpectedStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer server.Close()

	client := &http.Client{Timeout: 5 * time.Second}
	executor := NewExecutor(client)
	reqConfig := RequestConfig{
		Method:         "GET",
		URL:            server.URL,
		ExpectedStatus: 201,
	}
	result := executor.Execute(reqConfig, 0, 0)
	if result.ErrorCategory != "validation_error" {
		t.Errorf("expected validation_error, got %q", result.ErrorCategory)
	}
}

func TestExecuteRequest_ValidationFailsOnMissingBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"error"}`))
	}))
	defer server.Close()

	client := &http.Client{Timeout: 5 * time.Second}
	executor := NewExecutor(client)
	reqConfig := RequestConfig{
		Method:       "GET",
		URL:          server.URL,
		BodyContains: "success",
	}
	result := executor.Execute(reqConfig, 0, 0)
	if result.ErrorCategory != "validation_error" {
		t.Errorf("expected validation_error, got %q", result.ErrorCategory)
	}
}

func TestExecuteRequest_ValidationPassesWhenMatching(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"status":"success"}`))
	}))
	defer server.Close()

	client := &http.Client{Timeout: 5 * time.Second}
	executor := NewExecutor(client)
	reqConfig := RequestConfig{
		Method:         "GET",
		URL:            server.URL,
		ExpectedStatus: 201,
		BodyContains:   "success",
	}
	result := executor.Execute(reqConfig, 0, 0)
	if result.ErrorCategory != "" {
		t.Errorf("expected no error category, got %q", result.ErrorCategory)
	}
	if result.StatusCode != 201 {
		t.Errorf("expected status 201, got %d", result.StatusCode)
	}
}

func TestExecuteRequest_CapturesConnectionError(t *testing.T) {
	reqConfig := RequestConfig{
		Method: "GET",
		URL:    "http://localhost:1",
	}

	executor := NewExecutor(&http.Client{})
	result := executor.Execute(reqConfig, 0, 0)

	if result.Error == "" {
		t.Error("expected error for unreachable host")
	}
	if result.StatusCode != 0 {
		t.Errorf("expected status 0 on error, got %d", result.StatusCode)
	}
	if result.ErrorCategory != "connection_error" {
		t.Errorf("expected 'connection_error', got %q", result.ErrorCategory)
	}
}
