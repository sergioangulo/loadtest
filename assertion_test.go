package main

import (
	"net/http"
	"testing"
)

func TestAssertionStatusEquals(t *testing.T) {
	a := Assertion{Source: "status", Op: "eq", Value: "200"}
	headers := http.Header{}

	err := a.Evaluate(200, headers, "")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	err = a.Evaluate(404, headers, "")
	if err == nil {
		t.Fatal("expected error for status mismatch")
	}
}

func TestAssertionHeaderContains(t *testing.T) {
	a := Assertion{Source: "header:Location", Op: "contains", Value: "premium"}
	headers := http.Header{"Location": []string{"https://cdn.example.com/image/test_premium.jpg"}}

	err := a.Evaluate(302, headers, "")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	headersMiss := http.Header{"Location": []string{"https://cdn.example.com/image/test_basic.jpg"}}
	err = a.Evaluate(302, headersMiss, "")
	if err == nil {
		t.Fatal("expected error when header does not contain value")
	}
}

func TestAssertionBodyContains(t *testing.T) {
	a := Assertion{Source: "body", Op: "contains", Value: "success"}

	err := a.Evaluate(200, http.Header{}, `{"result":"success"}`)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	err = a.Evaluate(200, http.Header{}, `{"result":"failure"}`)
	if err == nil {
		t.Fatal("expected error when body does not contain value")
	}
}

func TestAssertionNotContains(t *testing.T) {
	a := Assertion{Source: "header:Location", Op: "not_contains", Value: "premium"}
	headers := http.Header{"Location": []string{"https://cdn.example.com/image/test_basic.jpg"}}

	err := a.Evaluate(302, headers, "")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	headersHit := http.Header{"Location": []string{"https://cdn.example.com/image/test_premium.jpg"}}
	err = a.Evaluate(302, headersHit, "")
	if err == nil {
		t.Fatal("expected error when header contains forbidden value")
	}
}

func TestAssertionHeaderMissing(t *testing.T) {
	a := Assertion{Source: "header:Location", Op: "contains", Value: "premium"}

	err := a.Evaluate(404, http.Header{}, "")
	if err == nil {
		t.Fatal("expected error when header is absent")
	}
}
