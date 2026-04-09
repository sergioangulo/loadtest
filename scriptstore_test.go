package main

import (
	"testing"
)

func TestScriptStore_SaveAndLoad(t *testing.T) {
	store := NewScriptStore(t.TempDir())
	script := "GET https://api.example.com/health\nphase 0-5s, rps:10, dist:uniform\n"

	if err := store.Save("my-script", script); err != nil {
		t.Fatalf("unexpected error saving: %v", err)
	}

	loaded, err := store.Load("my-script")
	if err != nil {
		t.Fatalf("unexpected error loading: %v", err)
	}
	if loaded != script {
		t.Errorf("expected script content, got %q", loaded)
	}
}

func TestScriptStore_List(t *testing.T) {
	store := NewScriptStore(t.TempDir())
	store.Save("alpha", "GET https://a.com\nphase 0-1s, rps:1, dist:uniform\n")
	store.Save("beta", "GET https://b.com\nphase 0-1s, rps:1, dist:uniform\n")

	names, err := store.List()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(names) != 2 {
		t.Errorf("expected 2 scripts, got %d", len(names))
	}
}

func TestScriptStore_Delete(t *testing.T) {
	store := NewScriptStore(t.TempDir())
	store.Save("temp", "GET https://a.com\nphase 0-1s, rps:1, dist:uniform\n")

	if err := store.Delete("temp"); err != nil {
		t.Fatalf("unexpected error deleting: %v", err)
	}
	_, err := store.Load("temp")
	if err == nil {
		t.Fatal("expected error loading deleted script")
	}
}
