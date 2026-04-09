package main

import (
	"fmt"
	"strings"
)

func ParseCurl(raw string) (RequestConfig, error) {
	raw = normalizeCurlInput(raw)
	if raw == "" {
		return RequestConfig{}, fmt.Errorf("empty curl command")
	}

	tokens := tokenize(raw)
	if len(tokens) == 0 || tokens[0] != "curl" {
		return RequestConfig{}, fmt.Errorf("input must start with 'curl'")
	}

	return extractRequestFromTokens(tokens[1:])
}

func normalizeCurlInput(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.ReplaceAll(raw, "\\\n", " ")
	raw = strings.ReplaceAll(raw, "\\\r\n", " ")
	return raw
}

func tokenize(input string) []string {
	var tokens []string
	var current strings.Builder
	inSingle := false
	inDouble := false

	for i := 0; i < len(input); i++ {
		ch := input[i]

		switch {
		case ch == '\'' && !inDouble:
			inSingle = !inSingle
		case ch == '"' && !inSingle:
			inDouble = !inDouble
		case ch == ' ' && !inSingle && !inDouble:
			if current.Len() > 0 {
				tokens = append(tokens, current.String())
				current.Reset()
			}
		default:
			current.WriteByte(ch)
		}
	}

	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}
	return tokens
}

func extractRequestFromTokens(tokens []string) (RequestConfig, error) {
	var req RequestConfig
	explicitMethod := false
	hasData := false

	for i := 0; i < len(tokens); i++ {
		token := tokens[i]

		switch {
		case token == "-X" || token == "--request":
			i++
			if i < len(tokens) {
				req.Method = strings.ToUpper(tokens[i])
				explicitMethod = true
			}
		case token == "-H" || token == "--header":
			i++
			if i < len(tokens) {
				header := parseHeaderValue(tokens[i])
				if header.Key != "" {
					req.Headers = append(req.Headers, header)
				}
			}
		case token == "-d" || token == "--data" || token == "--data-raw" || token == "--data-binary":
			i++
			if i < len(tokens) {
				req.Body = tokens[i]
				hasData = true
			}
		case !strings.HasPrefix(token, "-"):
			if req.URL == "" {
				req.URL = token
			}
		}
	}

	if req.Method == "" {
		req.Method = resolveImplicitMethod(hasData, explicitMethod)
	}

	if req.URL == "" {
		return req, fmt.Errorf("no URL found in curl command")
	}

	return req, nil
}

func parseHeaderValue(headerStr string) Header {
	colonIndex := strings.Index(headerStr, ":")
	if colonIndex < 0 {
		return Header{}
	}
	return Header{
		Key:   strings.TrimSpace(headerStr[:colonIndex]),
		Value: strings.TrimSpace(headerStr[colonIndex+1:]),
	}
}

func resolveImplicitMethod(hasData, explicitMethod bool) string {
	if hasData && !explicitMethod {
		return "POST"
	}
	return "GET"
}
