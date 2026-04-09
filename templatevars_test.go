package main

import (
	"strconv"
	"strings"
	"testing"
)

func TestResolveTemplate_ReplacesRequestIndex(t *testing.T) {
	vars := TemplateVars{RequestIndex: 42}
	result := resolveTemplate("id={{.RequestIndex}}", vars)
	if result != "id=42" {
		t.Errorf("expected 'id=42', got %q", result)
	}
}

func TestResolveTemplate_ReplacesRandomInt(t *testing.T) {
	vars := TemplateVars{RequestIndex: 0}
	result := resolveTemplate("val={{.RandomInt}}", vars)
	parts := strings.SplitN(result, "=", 2)
	if len(parts) != 2 {
		t.Fatalf("unexpected format: %q", result)
	}
	_, err := strconv.Atoi(parts[1])
	if err != nil {
		t.Errorf("expected integer after =, got %q", parts[1])
	}
}

func TestResolveTemplate_ReplacesTimestamp(t *testing.T) {
	vars := TemplateVars{RequestIndex: 0}
	result := resolveTemplate("ts={{.Timestamp}}", vars)
	if !strings.HasPrefix(result, "ts=") || result == "ts=" {
		t.Errorf("expected timestamp after ts=, got %q", result)
	}
}

func TestResolveTemplate_PassthroughPlainText(t *testing.T) {
	vars := TemplateVars{RequestIndex: 0}
	result := resolveTemplate("no templates here", vars)
	if result != "no templates here" {
		t.Errorf("expected passthrough, got %q", result)
	}
}
