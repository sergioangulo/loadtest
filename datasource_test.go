package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDataSource_LoadFromCSVString(t *testing.T) {
	ds, err := NewDataSourceFromCSV("name,email\nalice,alice@test.com\nbob,bob@test.com\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ds.Headers()) != 2 {
		t.Fatalf("expected 2 headers, got %d", len(ds.Headers()))
	}
	if ds.Len() != 2 {
		t.Fatalf("expected 2 rows, got %d", ds.Len())
	}
}

func TestDataSource_RowByIndex(t *testing.T) {
	ds, _ := NewDataSourceFromCSV("name,email\nalice,alice@test.com\nbob,bob@test.com\n")

	row0 := ds.Row(0)
	if row0["name"] != "alice" {
		t.Errorf("expected alice, got %q", row0["name"])
	}
	if row0["email"] != "alice@test.com" {
		t.Errorf("expected alice@test.com, got %q", row0["email"])
	}

	row1 := ds.Row(1)
	if row1["name"] != "bob" {
		t.Errorf("expected bob, got %q", row1["name"])
	}
}

func TestDataSource_CyclesWhenIndexExceedsRows(t *testing.T) {
	ds, _ := NewDataSourceFromCSV("id\n1\n2\n3\n")

	if ds.Row(3)["id"] != "1" {
		t.Errorf("expected cycling to row 0, got %q", ds.Row(3)["id"])
	}
	if ds.Row(5)["id"] != "3" {
		t.Errorf("expected cycling to row 2, got %q", ds.Row(5)["id"])
	}
}

func TestDataSource_LoadFromFile(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "users.csv")
	os.WriteFile(csvPath, []byte("name,age\ncharlie,30\ndiana,25\n"), 0644)

	ds, err := NewDataSourceFromFile(csvPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ds.Len() != 2 {
		t.Fatalf("expected 2 rows, got %d", ds.Len())
	}
	if ds.Row(0)["name"] != "charlie" {
		t.Errorf("expected charlie, got %q", ds.Row(0)["name"])
	}
}

func TestDataSource_EmptyCSVReturnsError(t *testing.T) {
	_, err := NewDataSourceFromCSV("")
	if err == nil {
		t.Fatal("expected error for empty CSV")
	}
}

func TestDataSource_HeaderOnlyReturnsError(t *testing.T) {
	_, err := NewDataSourceFromCSV("name,email\n")
	if err == nil {
		t.Fatal("expected error for header-only CSV")
	}
}
