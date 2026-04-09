package main

import "strings"

type ProcessStep struct {
	Request RequestConfig `json:"request"`
	WaitMs  int           `json:"wait_ms,omitempty"`
	Echo    string        `json:"echo,omitempty"`
}

type ProcessConfig struct {
	Name  string        `json:"name"`
	Steps []ProcessStep `json:"steps"`
}

func (p ProcessConfig) ResolveWith(vars map[string]string) ProcessConfig {
	resolved := ProcessConfig{Name: p.Name, Steps: make([]ProcessStep, len(p.Steps))}
	for i, step := range p.Steps {
		resolved.Steps[i] = ProcessStep{
			Request: resolveRequestVars(step.Request, vars),
		}
	}
	return resolved
}

func resolveRequestVars(req RequestConfig, vars map[string]string) RequestConfig {
	result := RequestConfig{
		Method:         req.Method,
		URL:            replaceVars(req.URL, vars),
		Body:           replaceVars(req.Body, vars),
		ExpectedStatus: req.ExpectedStatus,
		BodyContains:   req.BodyContains,
		Headers:        make([]Header, len(req.Headers)),
	}
	for i, h := range req.Headers {
		result.Headers[i] = Header{Key: h.Key, Value: replaceVars(h.Value, vars)}
	}
	return result
}

func replaceVars(s string, vars map[string]string) string {
	for k, v := range vars {
		s = strings.ReplaceAll(s, "{"+k+"}", v)
	}
	return s
}
