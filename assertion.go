package main

import (
	"fmt"
	"net/http"
	"strings"
)

type Assertion struct {
	Source string `json:"source"`
	Op     string `json:"op"`
	Value  string `json:"value"`
}

func (a Assertion) Evaluate(statusCode int, headers http.Header, body string) error {
	actual := a.resolveSource(statusCode, headers)
	if actual == "" && a.sourceIsHeader() && headers.Get(a.headerName()) == "" {
		return fmt.Errorf("assertion failed: header %q not found in response", a.headerName())
	}
	return a.compare(actual, body)
}

func (a Assertion) resolveSource(statusCode int, headers http.Header) string {
	if a.Source == "status" {
		return fmt.Sprintf("%d", statusCode)
	}
	if a.sourceIsHeader() {
		return headers.Get(a.headerName())
	}
	return ""
}

func (a Assertion) sourceIsHeader() bool {
	return strings.HasPrefix(a.Source, "header:")
}

func (a Assertion) headerName() string {
	return strings.TrimPrefix(a.Source, "header:")
}

func (a Assertion) compare(actual, body string) error {
	target := actual
	if a.Source == "body" {
		target = body
	}
	switch a.Op {
	case "eq":
		if target != a.Value {
			return fmt.Errorf("assertion failed: %s expected %q, got %q", a.Source, a.Value, target)
		}
	case "contains":
		if !strings.Contains(target, a.Value) {
			return fmt.Errorf("assertion failed: %s expected to contain %q, got %q", a.Source, a.Value, target)
		}
	case "not_contains":
		if strings.Contains(target, a.Value) {
			return fmt.Errorf("assertion failed: %s expected NOT to contain %q, got %q", a.Source, a.Value, target)
		}
	default:
		return fmt.Errorf("assertion: unknown operator %q", a.Op)
	}
	return nil
}
