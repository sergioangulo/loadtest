package main

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const maxBodyCapture = 1024

type RequestResult struct {
	Timestamp     time.Time     `json:"timestamp"`
	Latency       time.Duration `json:"latency"`
	StatusCode    int           `json:"status_code"`
	Error         string        `json:"error"`
	ErrorCategory string        `json:"error_category"`
	ResponseBody  string        `json:"response_body"`
	PhaseIndex    int           `json:"phase_index"`
	SecondIndex   int           `json:"second_index"`
	StepLabel         string        `json:"step_label,omitempty"`
	AssertionFailures []string      `json:"assertion_failures,omitempty"`
}

type Executor struct {
	client       *http.Client
	requestCount int64
}

func NewExecutor(client *http.Client) *Executor {
	return &Executor{client: client}
}

func (e *Executor) Execute(reqConfig RequestConfig, phaseIndex, secondIndex int) RequestResult {
	start := time.Now()

	idx := atomic.AddInt64(&e.requestCount, 1) - 1
	vars := TemplateVars{RequestIndex: int(idx)}
	resolvedConfig := resolveRequestConfig(reqConfig, vars)

	req, err := buildHTTPRequest(resolvedConfig)
	if err != nil {
		return RequestResult{
			Timestamp:   start,
			Latency:     time.Since(start),
			Error:       err.Error(),
			PhaseIndex:  phaseIndex,
			SecondIndex: secondIndex,
		}
	}

	for _, header := range resolvedConfig.Headers {
		req.Header.Set(header.Key, header.Value)
	}

	client := e.client
	if resolvedConfig.NoRedirect {
		client = noRedirectClient(e.client)
	}

	resp, err := client.Do(req)
	latency := time.Since(start)

	if err != nil {
		category := classifyError(err)
		return RequestResult{
			Timestamp:     start,
			Latency:       latency,
			Error:         err.Error(),
			ErrorCategory: category,
			PhaseIndex:    phaseIndex,
			SecondIndex:   secondIndex,
		}
	}
	defer resp.Body.Close()

	result := RequestResult{
		Timestamp:   start,
		Latency:     latency,
		StatusCode:  resp.StatusCode,
		PhaseIndex:  phaseIndex,
		SecondIndex: secondIndex,
	}

	hasAssertions := len(reqConfig.Assertions) > 0
	needsBody := resp.StatusCode >= 400 || reqConfig.BodyContains != "" || hasBodyAssertion(reqConfig.Assertions)
	var bodyStr string
	if needsBody {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxBodyCapture))
		bodyStr = string(body)
	}

	if resp.StatusCode >= 400 {
		result.ErrorCategory = "http_error"
		result.ResponseBody = bodyStr
	}

	if reqConfig.ExpectedStatus > 0 && resp.StatusCode != reqConfig.ExpectedStatus {
		result.ErrorCategory = "validation_error"
		result.Error = fmt.Sprintf("expected status %d, got %d", reqConfig.ExpectedStatus, resp.StatusCode)
		result.ResponseBody = bodyStr
	}

	if reqConfig.BodyContains != "" && !strings.Contains(bodyStr, reqConfig.BodyContains) {
		result.ErrorCategory = "validation_error"
		result.Error = fmt.Sprintf("body does not contain %q", reqConfig.BodyContains)
		result.ResponseBody = bodyStr
	}

	if hasAssertions && result.Error == "" {
		for _, assertion := range reqConfig.Assertions {
			if err := assertion.Evaluate(resp.StatusCode, resp.Header, bodyStr); err != nil {
				result.AssertionFailures = append(result.AssertionFailures, err.Error())
			}
		}
		if len(result.AssertionFailures) > 0 {
			result.ErrorCategory = "assertion_error"
			result.Error = result.AssertionFailures[0]
		}
	}

	return result
}

func (e *Executor) ExecuteProcess(process ProcessConfig, phaseIndex, secondIndex int) []RequestResult {
	var results []RequestResult
	stepNum := 0
	for _, step := range process.Steps {
		if step.WaitMs > 0 && step.Request.URL == "" {
			time.Sleep(time.Duration(step.WaitMs) * time.Millisecond)
			continue
		}
		if step.Echo != "" && step.Request.URL == "" {
			continue
		}
		stepNum++
		result := e.Execute(step.Request, phaseIndex, secondIndex)
		result.StepLabel = fmt.Sprintf("%s/step-%d", process.Name, stepNum)
		results = append(results, result)
		if result.Error != "" {
			break
		}
	}
	return results
}

func buildHTTPRequest(cfg RequestConfig) (*http.Request, error) {
	if len(cfg.FormFiles) == 0 {
		return http.NewRequest(cfg.Method, cfg.URL, strings.NewReader(cfg.Body))
	}
	return buildMultipartRequest(cfg)
}

func buildMultipartRequest(cfg RequestConfig) (*http.Request, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	for _, field := range cfg.FormFields {
		if err := writer.WriteField(field.Name, field.Value); err != nil {
			return nil, fmt.Errorf("writing form field %s: %w", field.Name, err)
		}
	}

	for _, ff := range cfg.FormFiles {
		if err := addFileToWriter(writer, ff); err != nil {
			return nil, err
		}
	}

	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("closing multipart writer: %w", err)
	}

	req, err := http.NewRequest(cfg.Method, cfg.URL, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req, nil
}

func addFileToWriter(writer *multipart.Writer, ff FormFile) error {
	file, err := os.Open(ff.FilePath)
	if err != nil {
		return fmt.Errorf("opening file %s: %w", ff.FilePath, err)
	}
	defer file.Close()

	part, err := writer.CreateFormFile(ff.FieldName, filepath.Base(ff.FilePath))
	if err != nil {
		return fmt.Errorf("creating form file %s: %w", ff.FieldName, err)
	}
	if _, err := io.Copy(part, file); err != nil {
		return fmt.Errorf("copying file %s: %w", ff.FilePath, err)
	}
	return nil
}

func noRedirectClient(base *http.Client) *http.Client {
	return &http.Client{
		Transport: base.Transport,
		Timeout:   base.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func hasBodyAssertion(assertions []Assertion) bool {
	for _, a := range assertions {
		if a.Source == "body" {
			return true
		}
	}
	return false
}

func classifyError(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "Timeout") || strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline") {
		return "timeout"
	}
	if strings.Contains(msg, "connection refused") || strings.Contains(msg, "no such host") || strings.Contains(msg, "dial") {
		return "connection_error"
	}
	return "request_error"
}
