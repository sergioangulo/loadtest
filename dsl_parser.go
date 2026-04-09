package main

import (
	"strings"
)

type DSLCommand struct {
	Kind   string
	Method string
	Key    string
	Value  string
}

var httpMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "DELETE": true, "PATCH": true, "HEAD": true, "OPTIONS": true,
}

func parseDSLLine(raw string) DSLCommand {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return DSLCommand{}
	}
	return classifyDSLLine(line)
}

func classifyDSLLine(line string) DSLCommand {
	firstWord, rest := splitFirst(line)
	upper := strings.ToUpper(firstWord)

	if httpMethods[upper] {
		return DSLCommand{Kind: "request", Method: upper, Value: strings.TrimSpace(rest)}
	}

	switch {
	case strings.HasPrefix(line, "SCENARIO ") && strings.HasSuffix(strings.TrimSpace(line), ":"):
		name := strings.TrimSuffix(strings.TrimSpace(rest), ":")
		return DSLCommand{Kind: "scenario", Value: strings.TrimSpace(name)}
	case firstWord == "header":
		k, v := splitFirst(rest)
		k = strings.TrimSuffix(k, ":")
		return DSLCommand{Kind: "header", Key: k, Value: strings.TrimSpace(v)}
	case firstWord == "body":
		return DSLCommand{Kind: "body", Value: strings.TrimSpace(rest)}
	case firstWord == "expect_status":
		return DSLCommand{Kind: "expect_status", Value: strings.TrimSpace(rest)}
	case firstWord == "expect_body":
		return DSLCommand{Kind: "expect_body", Value: strings.TrimSpace(rest)}
	case firstWord == "phase":
		return DSLCommand{Kind: "phase", Value: strings.TrimSpace(rest)}
	case firstWord == "set":
		k, v := splitFirst(rest)
		k = strings.TrimSuffix(k, ":")
		return DSLCommand{Kind: "set", Key: k, Value: strings.TrimSpace(v)}
	case firstWord == "assert":
		return DSLCommand{Kind: "assert", Value: strings.TrimSpace(rest)}
	case firstWord == "think_time":
		return DSLCommand{Kind: "think_time", Value: strings.TrimSpace(rest)}
	case firstWord == "timeout":
		return DSLCommand{Kind: "timeout", Value: strings.TrimSpace(rest)}
	case firstWord == "connections":
		return DSLCommand{Kind: "connections", Value: strings.TrimSpace(rest)}
	case firstWord == "no_redirect":
		return DSLCommand{Kind: "no_redirect"}
	case firstWord == "form_field":
		k, v := splitFirst(rest)
		k = strings.TrimSuffix(k, ":")
		return DSLCommand{Kind: "form_field", Key: k, Value: strings.TrimSpace(v)}
	case firstWord == "form_file":
		k, v := splitFirst(rest)
		k = strings.TrimSuffix(k, ":")
		return DSLCommand{Kind: "form_file", Key: k, Value: strings.TrimSpace(v)}
	case strings.HasPrefix(line, "echo:"):
		return DSLCommand{Kind: "echo", Value: strings.TrimSpace(line[5:])}
	case strings.HasPrefix(line, "wait:"):
		return DSLCommand{Kind: "wait", Value: strings.TrimSpace(line[5:])}
	}
	return DSLCommand{}
}

func splitFirst(s string) (string, string) {
	s = strings.TrimSpace(s)
	idx := strings.IndexAny(s, " \t")
	if idx < 0 {
		return s, ""
	}
	return s[:idx], strings.TrimSpace(s[idx+1:])
}
