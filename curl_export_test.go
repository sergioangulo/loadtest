package main

import (
	"testing"
)

func TestBuildCurl_SimpleGET(t *testing.T) {
	req := RequestConfig{
		Method: "GET",
		URL:    "https://example.com/api",
	}

	curl := BuildCurl(req)

	if curl != "curl 'https://example.com/api'" {
		t.Errorf("unexpected curl: %s", curl)
	}
}

func TestBuildCurl_POSTWithBody(t *testing.T) {
	req := RequestConfig{
		Method: "POST",
		URL:    "https://example.com/api",
		Body:   `{"name":"test"}`,
	}

	curl := BuildCurl(req)

	expected := `curl -X POST 'https://example.com/api' --data-raw '{"name":"test"}'`
	if curl != expected {
		t.Errorf("expected:\n%s\ngot:\n%s", expected, curl)
	}
}

func TestBuildCurl_WithHeaders(t *testing.T) {
	req := RequestConfig{
		Method: "GET",
		URL:    "https://example.com/api",
		Headers: []Header{
			{Key: "Content-Type", Value: "application/json"},
			{Key: "Authorization", Value: "Bearer token123"},
		},
	}

	curl := BuildCurl(req)

	expected := `curl 'https://example.com/api' -H 'Content-Type: application/json' -H 'Authorization: Bearer token123'`
	if curl != expected {
		t.Errorf("expected:\n%s\ngot:\n%s", expected, curl)
	}
}

func TestBuildCurl_PUTWithHeadersAndBody(t *testing.T) {
	req := RequestConfig{
		Method: "PUT",
		URL:    "https://example.com/api/1",
		Headers: []Header{
			{Key: "Content-Type", Value: "application/json"},
		},
		Body: `{"name":"updated"}`,
	}

	curl := BuildCurl(req)

	expected := `curl -X PUT 'https://example.com/api/1' -H 'Content-Type: application/json' --data-raw '{"name":"updated"}'`
	if curl != expected {
		t.Errorf("expected:\n%s\ngot:\n%s", expected, curl)
	}
}

func TestBuildCurl_DELETE(t *testing.T) {
	req := RequestConfig{
		Method: "DELETE",
		URL:    "https://example.com/api/1",
	}

	curl := BuildCurl(req)

	expected := `curl -X DELETE 'https://example.com/api/1'`
	if curl != expected {
		t.Errorf("expected:\n%s\ngot:\n%s", expected, curl)
	}
}

func TestBuildCurl_URLWithSingleQuotes(t *testing.T) {
	req := RequestConfig{
		Method: "GET",
		URL:    "https://example.com/api?foo=bar&baz=qux",
	}

	curl := BuildCurl(req)

	expected := `curl 'https://example.com/api?foo=bar&baz=qux'`
	if curl != expected {
		t.Errorf("expected:\n%s\ngot:\n%s", expected, curl)
	}
}
