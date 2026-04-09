package main

import (
	"strings"
	"testing"
)

func TestDSLScope_SetAndResolve(t *testing.T) {
	scope := NewDSLScope()
	scope.Set("base", `"https://api.example.com"`)
	result := scope.Resolve("url is {base}")
	if result != "url is https://api.example.com" {
		t.Errorf("expected resolved string, got %q", result)
	}
}

func TestDSLScope_StampBuiltIn(t *testing.T) {
	scope := NewDSLScope()
	result := scope.Resolve("ts-{stamp}")
	if !strings.HasPrefix(result, "ts-") || len(result) < 10 {
		t.Errorf("expected stamp to be resolved, got %q", result)
	}
}

func TestDSLScope_ConcatExpression(t *testing.T) {
	scope := NewDSLScope()
	scope.Set("prefix", `"load-test-" + {stamp}`)
	val := scope.Get("prefix")
	if !strings.HasPrefix(val, "load-test-") {
		t.Errorf("expected concatenated value, got %q", val)
	}
}

func TestDSLScope_EnvBuiltIn(t *testing.T) {
	t.Setenv("TEST_DSL_VAR", "hello123")
	scope := NewDSLScope()
	result := scope.Resolve("{env:TEST_DSL_VAR}")
	if result != "hello123" {
		t.Errorf("expected env value, got %q", result)
	}
}

func TestDSLScope_UnknownVarPreserved(t *testing.T) {
	scope := NewDSLScope()
	result := scope.Resolve("keep {unknown} as is")
	if result != "keep {unknown} as is" {
		t.Errorf("expected preserved placeholder, got %q", result)
	}
}
