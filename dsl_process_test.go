package main

import (
	"testing"
)

func TestCompileDSL_ProcessBlock(t *testing.T) {
	script := `
set base: "https://api.example.com"

PROCESS create_user:
POST {base}/users
  header Content-Type: application/json
  body {"name":"{name}"}
  expect_status 201
GET {base}/users/{user_id}
  expect_status 200
END

phase 0-5s, rps:2, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.Process == nil {
		t.Fatal("expected process to be set")
	}
	if config.Process.Name != "create_user" {
		t.Errorf("expected process name 'create_user', got %q", config.Process.Name)
	}
	if len(config.Process.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(config.Process.Steps))
	}
	if config.Process.Steps[0].Request.Method != "POST" {
		t.Errorf("expected POST, got %s", config.Process.Steps[0].Request.Method)
	}
	if config.Process.Steps[0].Request.URL != "https://api.example.com/users" {
		t.Errorf("expected resolved URL, got %q", config.Process.Steps[0].Request.URL)
	}
	if config.Process.Steps[1].Request.Method != "GET" {
		t.Errorf("expected GET, got %s", config.Process.Steps[1].Request.Method)
	}
}

func TestCompileDSL_ProcessWithInlineData(t *testing.T) {
	script := `
PROCESS greet:
POST https://api.example.com/greet
  body {"name":"{name}"}
END

DATA csv:
name
alice
bob
END

phase 0-5s, rps:2, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.Process == nil {
		t.Fatal("expected process to be set")
	}
	if config.Process.Name != "greet" {
		t.Errorf("expected process name 'greet', got %q", config.Process.Name)
	}
	if config.DataSource == nil {
		t.Fatal("expected data source to be set")
	}
	if config.DataSource.Len() != 2 {
		t.Fatalf("expected 2 data rows, got %d", config.DataSource.Len())
	}
	if config.DataSource.Row(0)["name"] != "alice" {
		t.Errorf("expected alice, got %q", config.DataSource.Row(0)["name"])
	}
}

func TestCompileDSL_ProcessWithWaitAndEcho(t *testing.T) {
	script := `
PROCESS upload_flow:
POST https://api.example.com/upload
  header Authorization: Bearer abc
  expect_status 200
echo: uploading resource
wait:5000
GET https://api.example.com/resource
  expect_status 200
END

phase 0-1s, rps:1, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.Process == nil {
		t.Fatal("expected process")
	}
	steps := config.Process.Steps
	if len(steps) != 4 {
		t.Fatalf("expected 4 steps (POST, echo, wait, GET), got %d", len(steps))
	}
	if steps[1].Echo != "uploading resource" {
		t.Errorf("expected echo step, got %+v", steps[1])
	}
	if steps[2].WaitMs != 5000 {
		t.Errorf("expected wait 5000ms, got %d", steps[2].WaitMs)
	}
	if steps[3].Request.Method != "GET" {
		t.Errorf("expected GET, got %s", steps[3].Request.Method)
	}
}

func TestCompileDSL_ProcessWithAssertAndNoRedirect(t *testing.T) {
	script := `
PROCESS check_redirect:
GET https://api.example.com/resource
  header Authorization: Bearer abc
  no_redirect
  assert status eq 302
  assert header:Location contains cdn.example.com
END

phase 0-1s, rps:1, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	step := config.Process.Steps[0]
	if !step.Request.NoRedirect {
		t.Error("expected NoRedirect to be true")
	}
	if len(step.Request.Assertions) != 2 {
		t.Fatalf("expected 2 assertions, got %d", len(step.Request.Assertions))
	}
	if step.Request.Assertions[0].Source != "status" || step.Request.Assertions[0].Op != "eq" || step.Request.Assertions[0].Value != "302" {
		t.Errorf("unexpected assertion[0]: %+v", step.Request.Assertions[0])
	}
	if step.Request.Assertions[1].Source != "header:Location" || step.Request.Assertions[1].Op != "contains" || step.Request.Assertions[1].Value != "cdn.example.com" {
		t.Errorf("unexpected assertion[1]: %+v", step.Request.Assertions[1])
	}
}

func TestCompileDSL_ProcessWithFormFileAndField(t *testing.T) {
	script := `
PROCESS upload:
POST https://api.example.com/upload
  header Authorization: Bearer abc
  form_field category: assets
  form_file image: ./file.jpg
  expect_status 200
END

phase 0-1s, rps:1, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	step := config.Process.Steps[0]
	if len(step.Request.FormFields) != 1 {
		t.Fatalf("expected 1 form field, got %d", len(step.Request.FormFields))
	}
	if step.Request.FormFields[0].Name != "category" || step.Request.FormFields[0].Value != "assets" {
		t.Errorf("unexpected form field: %+v", step.Request.FormFields[0])
	}
	if len(step.Request.FormFiles) != 1 {
		t.Fatalf("expected 1 form file, got %d", len(step.Request.FormFiles))
	}
	if step.Request.FormFiles[0].FieldName != "image" || step.Request.FormFiles[0].FilePath != "./file.jpg" {
		t.Errorf("unexpected form file: %+v", step.Request.FormFiles[0])
	}
}

func TestCompileDSL_ProcessWithNotContainsAssertion(t *testing.T) {
	script := `
PROCESS check_theme:
GET https://api.example.com/resource
  no_redirect
  assert status eq 302
  assert header:Location not_contains old_theme
END

phase 0-1s, rps:1, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	step := config.Process.Steps[0]
	if len(step.Request.Assertions) != 2 {
		t.Fatalf("expected 2 assertions, got %d", len(step.Request.Assertions))
	}
	a := step.Request.Assertions[1]
	if a.Source != "header:Location" || a.Op != "not_contains" || a.Value != "old_theme" {
		t.Errorf("expected not_contains assertion, got %+v", a)
	}
}

func TestCompileDSL_ProcessKeepsBackcompat(t *testing.T) {
	script := `
GET https://api.example.com/health
  expect_status 200
phase 0-5s, rps:10, dist:uniform
`
	config, err := CompileDSL(script)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.Process != nil {
		t.Error("expected no process for simple request DSL")
	}
	if len(config.Requests) != 1 {
		t.Fatalf("expected 1 request, got %d", len(config.Requests))
	}
}
