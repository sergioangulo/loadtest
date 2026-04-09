package main

import (
	"encoding/json"
	"fmt"
)

type Distribution string

const (
	DistUniform Distribution = "uniform"
	DistRandom  Distribution = "random"
	DistBurst   Distribution = "burst"
	DistRamp    Distribution = "ramp"
)

type Header struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type FormField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type FormFile struct {
	FieldName string `json:"field_name"`
	FilePath  string `json:"file_path"`
}

type RequestConfig struct {
	Method         string      `json:"method"`
	URL            string      `json:"url"`
	Headers        []Header    `json:"headers"`
	Body           string      `json:"body"`
	ExpectedStatus int         `json:"expected_status"`
	BodyContains   string      `json:"body_contains"`
	NoRedirect     bool        `json:"no_redirect,omitempty"`
	Assertions     []Assertion `json:"assertions,omitempty"`
	FormFields     []FormField `json:"form_fields,omitempty"`
	FormFiles      []FormFile  `json:"form_files,omitempty"`
}

type Phase struct {
	FromSecond   int          `json:"from_second"`
	ToSecond     int          `json:"to_second"`
	RPS          int          `json:"rps"`
	RPSEnd       int          `json:"rps_end"`
	Distribution Distribution `json:"distribution"`
}

type TLSConfig struct {
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
	CertFile           string `json:"cert_file"`
	KeyFile            string `json:"key_file"`
}

type TestConfig struct {
	Request         RequestConfig   `json:"request"`
	Requests        []RequestConfig `json:"requests"`
	Process         *ProcessConfig  `json:"process,omitempty"`
	DataSource      *DataSource     `json:"-"`
	Phases          []Phase         `json:"phases"`
	TimeoutSeconds  int             `json:"timeout_seconds"`
	MaxConnsPerHost int             `json:"max_conns_per_host"`
	ThinkTimeMs     int             `json:"think_time_ms"`
	TLS             TLSConfig       `json:"tls"`
	Thresholds      Thresholds      `json:"thresholds"`
}

func ValidateTestConfig(config *TestConfig) error {
	hasRequest := config.Request.URL != "" || len(config.Requests) > 0
	hasProcess := config.Process != nil && len(config.Process.Steps) > 0
	if !hasRequest && !hasProcess {
		return fmt.Errorf("request URL or process is required")
	}
	if len(config.Phases) == 0 {
		return fmt.Errorf("at least one phase is required")
	}
	for i, phase := range config.Phases {
		if phase.RPS <= 0 {
			return fmt.Errorf("phase %d: rps must be greater than 0", i)
		}
		if phase.FromSecond >= phase.ToSecond {
			return fmt.Errorf("phase %d: from_second must be less than to_second", i)
		}
	}
	return nil
}

const (
	defaultTimeoutSeconds  = 300
	defaultMaxConnsPerHost = 1000
)

func ParseTestConfig(data []byte) (*TestConfig, error) {
	var config TestConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("invalid JSON config: %w", err)
	}
	if config.TimeoutSeconds <= 0 {
		config.TimeoutSeconds = defaultTimeoutSeconds
	}
	if config.MaxConnsPerHost <= 0 {
		config.MaxConnsPerHost = defaultMaxConnsPerHost
	}
	if len(config.Requests) == 0 && config.Request.URL != "" {
		config.Requests = []RequestConfig{config.Request}
	}
	return &config, nil
}
