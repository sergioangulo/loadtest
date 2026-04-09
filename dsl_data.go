package main

import (
	"strings"
)

type DSLDataBlock struct {
	Name    string
	Headers []string
	Rows    []map[string]string
}

func parseDSLData(block string) (*DSLDataBlock, error) {
	lines := strings.Split(block, "\n")
	data := &DSLDataBlock{}

	headersParsed := false
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if !headersParsed {
			data.Headers = splitCSVFields(line)
			headersParsed = true
			continue
		}
		values := splitCSVFields(line)
		row := buildDataRow(data.Headers, values)
		data.Rows = append(data.Rows, row)
	}
	return data, nil
}

func splitCSVFields(line string) []string {
	parts := strings.Split(line, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		result = append(result, stripQuotes(strings.TrimSpace(p)))
	}
	return result
}

func stripQuotes(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

func buildDataRow(headers, values []string) map[string]string {
	row := make(map[string]string)
	for i, h := range headers {
		if i < len(values) {
			row[h] = values[i]
		}
	}
	return row
}

func expandRequestWithData(req RequestConfig, dataName string, data *DSLDataBlock) []RequestConfig {
	expanded := make([]RequestConfig, 0, len(data.Rows))
	for _, row := range data.Rows {
		clone := req
		clone.URL = replaceDataPlaceholders(clone.URL, dataName, row)
		clone.Body = replaceDataPlaceholders(clone.Body, dataName, row)
		clone.Headers = expandHeaders(clone.Headers, dataName, row)
		expanded = append(expanded, clone)
	}
	return expanded
}

func expandHeaders(headers []Header, dataName string, row map[string]string) []Header {
	result := make([]Header, len(headers))
	for i, h := range headers {
		result[i] = Header{
			Key:   replaceDataPlaceholders(h.Key, dataName, row),
			Value: replaceDataPlaceholders(h.Value, dataName, row),
		}
	}
	return result
}

func replaceDataPlaceholders(text, dataName string, row map[string]string) string {
	for field, value := range row {
		placeholder := "{" + dataName + "." + field + "}"
		text = strings.ReplaceAll(text, placeholder, value)
	}
	return text
}
