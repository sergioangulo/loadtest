package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExecuteNoRedirectCapturesLocationHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://cdn.example.com/image/test_premium.jpg")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()

	executor := NewExecutor(&http.Client{})
	config := RequestConfig{
		Method:     "GET",
		URL:        server.URL + "/resource",
		NoRedirect: true,
	}

	result := executor.Execute(config, 0, 0)

	if result.StatusCode != 302 {
		t.Errorf("expected 302, got %d", result.StatusCode)
	}
	if result.Error != "" {
		t.Errorf("unexpected error: %s", result.Error)
	}
}

func TestExecuteNoRedirectWithAssertions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://cdn.example.com/image/test_premium.jpg")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()

	executor := NewExecutor(&http.Client{})
	config := RequestConfig{
		Method:     "GET",
		URL:        server.URL + "/resource",
		NoRedirect: true,
		Assertions: []Assertion{
			{Source: "status", Op: "eq", Value: "302"},
			{Source: "header:Location", Op: "contains", Value: "premium"},
		},
	}

	result := executor.Execute(config, 0, 0)

	if result.Error != "" {
		t.Errorf("unexpected error: %s", result.Error)
	}
}

func TestExecuteAssertionFailureReportsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://cdn.example.com/image/test_basic.jpg")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()

	executor := NewExecutor(&http.Client{})
	config := RequestConfig{
		Method:     "GET",
		URL:        server.URL + "/resource",
		NoRedirect: true,
		Assertions: []Assertion{
			{Source: "header:Location", Op: "contains", Value: "premium"},
		},
	}

	result := executor.Execute(config, 0, 0)

	if result.Error == "" {
		t.Fatal("expected assertion error")
	}
}
