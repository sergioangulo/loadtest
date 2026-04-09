package main

import "strings"

func BuildCurl(req RequestConfig) string {
	var parts []string
	parts = append(parts, "curl")

	if req.Method != "" && req.Method != "GET" {
		parts = append(parts, "-X", req.Method)
	}

	parts = append(parts, "'"+req.URL+"'")

	for _, h := range req.Headers {
		parts = append(parts, "-H", "'"+h.Key+": "+h.Value+"'")
	}

	if req.Body != "" {
		parts = append(parts, "--data-raw", "'"+req.Body+"'")
	}

	return strings.Join(parts, " ")
}
