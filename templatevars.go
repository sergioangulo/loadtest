package main

import (
	"bytes"
	"math/rand"
	"text/template"
	"time"
)

type TemplateVars struct {
	RequestIndex int
	Timestamp    string
	RandomInt    int
}

func resolveRequestConfig(config RequestConfig, vars TemplateVars) RequestConfig {
	resolved := config
	resolved.URL = resolveTemplate(config.URL, vars)
	resolved.Body = resolveTemplate(config.Body, vars)
	for i, h := range resolved.Headers {
		resolved.Headers[i].Value = resolveTemplate(h.Value, vars)
	}
	return resolved
}

func resolveTemplate(input string, vars TemplateVars) string {
	if vars.Timestamp == "" {
		vars.Timestamp = time.Now().Format(time.RFC3339Nano)
	}
	vars.RandomInt = rand.Intn(1000000)

	tmpl, err := template.New("req").Parse(input)
	if err != nil {
		return input
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, vars); err != nil {
		return input
	}
	return buf.String()
}
