package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigStore_SaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	store := NewConfigStore(dir)

	config := TestConfig{
		Request: RequestConfig{
			Method:  "POST",
			URL:     "https://example.com/api",
			Headers: []Header{{Key: "Content-Type", Value: "application/json"}},
			Body:    `{"key":"value"}`,
		},
		Phases: []Phase{
			{FromSecond: 0, ToSecond: 10, RPS: 5, Distribution: DistUniform},
		},
	}

	err := store.Save("my-test", config)
	if err != nil {
		t.Fatalf("unexpected error saving: %v", err)
	}

	loaded, err := store.Load("my-test")
	if err != nil {
		t.Fatalf("unexpected error loading: %v", err)
	}

	if loaded.Request.Method != "POST" {
		t.Errorf("expected POST, got %s", loaded.Request.Method)
	}
	if loaded.Request.URL != "https://example.com/api" {
		t.Errorf("expected URL, got %s", loaded.Request.URL)
	}
	if len(loaded.Phases) != 1 {
		t.Fatalf("expected 1 phase, got %d", len(loaded.Phases))
	}
	if loaded.Phases[0].RPS != 5 {
		t.Errorf("expected RPS 5, got %d", loaded.Phases[0].RPS)
	}
}

func TestConfigStore_ListConfigs(t *testing.T) {
	dir := t.TempDir()
	store := NewConfigStore(dir)

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "https://example.com"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 1, RPS: 1, Distribution: DistUniform}},
	}

	store.Save("alpha", config)
	store.Save("beta", config)

	names, err := store.List()
	if err != nil {
		t.Fatalf("unexpected error listing: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("expected 2 configs, got %d", len(names))
	}
}

func TestConfigStore_LoadNonExistent(t *testing.T) {
	dir := t.TempDir()
	store := NewConfigStore(dir)

	_, err := store.Load("does-not-exist")
	if err == nil {
		t.Fatal("expected error loading non-existent config")
	}
}

func TestConfigStore_SaveCreatesDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "subdir", "configs")
	store := NewConfigStore(dir)

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "https://example.com"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 1, RPS: 1, Distribution: DistUniform}},
	}

	err := store.Save("test", config)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Error("expected directory to be created")
	}
}

func TestConfigStore_DeleteConfig(t *testing.T) {
	dir := t.TempDir()
	store := NewConfigStore(dir)

	config := TestConfig{
		Request: RequestConfig{Method: "GET", URL: "https://example.com"},
		Phases:  []Phase{{FromSecond: 0, ToSecond: 1, RPS: 1, Distribution: DistUniform}},
	}

	store.Save("to-delete", config)
	err := store.Delete("to-delete")
	if err != nil {
		t.Fatalf("unexpected error deleting: %v", err)
	}

	_, err = store.Load("to-delete")
	if err == nil {
		t.Fatal("expected error loading deleted config")
	}
}
