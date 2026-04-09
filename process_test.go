package main

import (
	"testing"
)

func TestProcessConfig_HasNameAndSteps(t *testing.T) {
	process := ProcessConfig{
		Name: "create_and_verify",
		Steps: []ProcessStep{
			{Request: RequestConfig{Method: "POST", URL: "https://api.example.com/users", Body: `{"name":"{name}"}`}},
			{Request: RequestConfig{Method: "GET", URL: "https://api.example.com/users/{user_id}"}},
		},
	}

	if process.Name != "create_and_verify" {
		t.Errorf("expected name, got %q", process.Name)
	}
	if len(process.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(process.Steps))
	}
	if process.Steps[0].Request.Method != "POST" {
		t.Errorf("expected POST, got %s", process.Steps[0].Request.Method)
	}
	if process.Steps[1].Request.Method != "GET" {
		t.Errorf("expected GET, got %s", process.Steps[1].Request.Method)
	}
}

func TestProcessConfig_ResolveVariables(t *testing.T) {
	process := ProcessConfig{
		Name: "create_user",
		Steps: []ProcessStep{
			{Request: RequestConfig{
				Method: "POST",
				URL:    "https://api.example.com/users",
				Body:   `{"name":"{name}","email":"{email}"}`,
			}},
		},
	}

	vars := map[string]string{"name": "alice", "email": "alice@test.com"}
	resolved := process.ResolveWith(vars)

	if resolved.Steps[0].Request.Body != `{"name":"alice","email":"alice@test.com"}` {
		t.Errorf("expected resolved body, got %q", resolved.Steps[0].Request.Body)
	}
}

func TestProcessConfig_ResolveKeepsOriginalIntact(t *testing.T) {
	process := ProcessConfig{
		Name: "test",
		Steps: []ProcessStep{
			{Request: RequestConfig{URL: "https://api.example.com/{id}"}},
		},
	}

	vars := map[string]string{"id": "42"}
	resolved := process.ResolveWith(vars)

	if process.Steps[0].Request.URL != "https://api.example.com/{id}" {
		t.Error("original process was mutated")
	}
	if resolved.Steps[0].Request.URL != "https://api.example.com/42" {
		t.Errorf("expected resolved URL, got %q", resolved.Steps[0].Request.URL)
	}
}
