package main

import (
	"fmt"
	"strconv"
	"strings"
)

type dslCompilerState struct {
	scope          *DSLScope
	config         *TestConfig
	currentRequest *RequestConfig
	dataBlocks     map[string]*DSLDataBlock
}

func CompileDSL(script string) (*TestConfig, error) {
	stripped, dataBlocks := extractDataBlocks(script)
	afterProcess, process, scope := extractProcessBlock(stripped)
	state := &dslCompilerState{
		scope:      scope,
		config:     &TestConfig{},
		dataBlocks: dataBlocks,
	}
	if process != nil {
		state.config.Process = process
	}
	state.compileDataSource()
	lines := strings.Split(afterProcess, "\n")
	for _, raw := range lines {
		resolved := state.scope.Resolve(raw)
		cmd := parseDSLLine(resolved)
		if cmd.Kind == "" {
			continue
		}
		if err := state.applyCommand(cmd); err != nil {
			return nil, err
		}
	}
	flushCurrentRequest(state.config, state.currentRequest)
	state.expandDataRequests()
	return state.config, nil
}

func (s *dslCompilerState) compileDataSource() {
	for name, block := range s.dataBlocks {
		if name == "csv" {
			rows := make([]map[string]string, len(block.Rows))
			copy(rows, block.Rows)
			s.config.DataSource = &DataSource{headers: block.Headers, rows: rows}
		}
	}
}

func extractProcessBlock(script string) (string, *ProcessConfig, *DSLScope) {
	scope := NewDSLScope()
	lines := strings.Split(script, "\n")
	var cleaned strings.Builder
	var processLines []string
	var processName string
	inProcess := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inProcess && strings.HasPrefix(trimmed, "set ") {
			cmd := parseDSLLine(trimmed)
			if cmd.Kind == "set" {
				scope.Set(cmd.Key, cmd.Value)
			}
		}
		if !inProcess && strings.HasPrefix(trimmed, "PROCESS ") && strings.HasSuffix(trimmed, ":") {
			processName = strings.TrimSuffix(strings.TrimPrefix(trimmed, "PROCESS "), ":")
			processName = strings.TrimSpace(processName)
			inProcess = true
			continue
		}
		if inProcess && trimmed == "END" {
			inProcess = false
			continue
		}
		if inProcess {
			processLines = append(processLines, line)
			continue
		}
		cleaned.WriteString(line + "\n")
	}

	if len(processLines) == 0 {
		return cleaned.String(), nil, scope
	}

	process := compileProcessSteps(processName, processLines, scope)
	return cleaned.String(), process, scope
}

func compileProcessSteps(name string, lines []string, scope *DSLScope) *ProcessConfig {
	var steps []ProcessStep
	var current *RequestConfig

	for _, raw := range lines {
		resolved := scope.Resolve(raw)
		cmd := parseDSLLine(resolved)
		if cmd.Kind == "" {
			continue
		}
		switch cmd.Kind {
		case "request":
			if current != nil {
				steps = append(steps, ProcessStep{Request: *current})
			}
			current = &RequestConfig{Method: cmd.Method, URL: cmd.Value}
		case "header", "body", "expect_status", "expect_body":
			applyRequestDetail(current, cmd)
		case "no_redirect", "assert", "form_field", "form_file":
			applyAdvancedDetail(current, cmd)
		case "wait":
			if current != nil {
				steps = append(steps, ProcessStep{Request: *current})
				current = nil
			}
			steps = append(steps, ProcessStep{WaitMs: parseDSLDurationMs(cmd.Value)})
		case "echo":
			if current != nil {
				steps = append(steps, ProcessStep{Request: *current})
				current = nil
			}
			steps = append(steps, ProcessStep{Echo: cmd.Value})
		}
	}
	if current != nil {
		steps = append(steps, ProcessStep{Request: *current})
	}
	return &ProcessConfig{Name: name, Steps: steps}
}

func (s *dslCompilerState) expandDataRequests() {
	if len(s.dataBlocks) == 0 {
		return
	}
	var expanded []RequestConfig
	for _, req := range s.config.Requests {
		matched := false
		for name, data := range s.dataBlocks {
			if containsDataPlaceholder(req, name) {
				expanded = append(expanded, expandRequestWithData(req, name, data)...)
				matched = true
				break
			}
		}
		if !matched {
			expanded = append(expanded, req)
		}
	}
	s.config.Requests = expanded
}

func containsDataPlaceholder(req RequestConfig, dataName string) bool {
	prefix := "{" + dataName + "."
	return strings.Contains(req.URL, prefix) ||
		strings.Contains(req.Body, prefix) ||
		headersContain(req.Headers, prefix)
}

func headersContain(headers []Header, substr string) bool {
	for _, h := range headers {
		if strings.Contains(h.Value, substr) {
			return true
		}
	}
	return false
}

func extractDataBlocks(script string) (string, map[string]*DSLDataBlock) {
	blocks := make(map[string]*DSLDataBlock)
	var cleaned strings.Builder
	lines := strings.Split(script, "\n")

	inData := false
	var dataName string
	var dataContent strings.Builder

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inData && strings.HasPrefix(trimmed, "DATA ") && strings.HasSuffix(trimmed, ":") {
			dataName = strings.TrimSuffix(strings.TrimPrefix(trimmed, "DATA "), ":")
			dataName = strings.TrimSpace(dataName)
			inData = true
			dataContent.Reset()
			continue
		}
		if inData && trimmed == "END" {
			parsed, _ := parseDSLData(dataContent.String())
			if parsed != nil {
				parsed.Name = dataName
				blocks[dataName] = parsed
			}
			inData = false
			continue
		}
		if inData {
			dataContent.WriteString(line + "\n")
			continue
		}
		cleaned.WriteString(line + "\n")
	}
	return cleaned.String(), blocks
}

func (s *dslCompilerState) applyCommand(cmd DSLCommand) error {
	switch cmd.Kind {
	case "set":
		s.scope.Set(cmd.Key, cmd.Value)
	case "request":
		s.currentRequest = flushAndStartRequest(s.config, s.currentRequest, cmd)
	case "header", "body", "expect_status", "expect_body":
		applyRequestDetail(s.currentRequest, cmd)
	case "phase":
		return s.addPhase(cmd.Value)
	case "timeout":
		s.config.TimeoutSeconds = parseDSLDurationSeconds(cmd.Value)
	case "think_time":
		s.config.ThinkTimeMs = parseDSLDurationMs(cmd.Value)
	case "connections":
		s.config.MaxConnsPerHost, _ = strconv.Atoi(cmd.Value)
	case "assert":
		parseAssertIntoThresholds(cmd.Value, &s.config.Thresholds)
	}
	return nil
}

func (s *dslCompilerState) addPhase(value string) error {
	phase, err := parseDSLPhase(value)
	if err != nil {
		return fmt.Errorf("invalid phase: %w", err)
	}
	s.config.Phases = append(s.config.Phases, phase)
	return nil
}

func applyRequestDetail(req *RequestConfig, cmd DSLCommand) {
	if req == nil {
		return
	}
	switch cmd.Kind {
	case "header":
		req.Headers = append(req.Headers, Header{Key: cmd.Key, Value: cmd.Value})
	case "body":
		req.Body = cmd.Value
	case "expect_status":
		req.ExpectedStatus, _ = strconv.Atoi(cmd.Value)
	case "expect_body":
		req.BodyContains = cmd.Value
	}
}

func applyAdvancedDetail(req *RequestConfig, cmd DSLCommand) {
	if req == nil {
		return
	}
	switch cmd.Kind {
	case "no_redirect":
		req.NoRedirect = true
	case "assert":
		req.Assertions = append(req.Assertions, parseStepAssertion(cmd.Value))
	case "form_field":
		req.FormFields = append(req.FormFields, FormField{Name: cmd.Key, Value: cmd.Value})
	case "form_file":
		req.FormFiles = append(req.FormFiles, FormFile{FieldName: cmd.Key, FilePath: cmd.Value})
	}
}

func parseStepAssertion(expr string) Assertion {
	parts := strings.Fields(expr)
	if len(parts) < 3 {
		return Assertion{Source: parts[0], Op: parts[1]}
	}
	return Assertion{Source: parts[0], Op: parts[1], Value: parts[2]}
}

func flushAndStartRequest(config *TestConfig, current *RequestConfig, cmd DSLCommand) *RequestConfig {
	flushCurrentRequest(config, current)
	return &RequestConfig{Method: cmd.Method, URL: cmd.Value}
}

func flushCurrentRequest(config *TestConfig, req *RequestConfig) {
	if req != nil {
		config.Requests = append(config.Requests, *req)
	}
}

func parseDSLPhase(value string) (Phase, error) {
	parts := splitDSLParams(value)
	phase := Phase{Distribution: DistUniform}

	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if strings.Contains(trimmed, "-") && strings.HasSuffix(trimmed, "s") && !strings.Contains(trimmed, ":") {
			fromTo := parseTimeRange(trimmed)
			phase.FromSecond = fromTo[0]
			phase.ToSecond = fromTo[1]
			continue
		}
		k, v := splitDSLKeyValue(trimmed)
		switch k {
		case "rps":
			parseRPS(v, &phase)
		case "dist":
			phase.Distribution = Distribution(v)
		}
	}
	return phase, nil
}

func splitDSLParams(value string) []string {
	return strings.Split(value, ",")
}

func splitDSLKeyValue(s string) (string, string) {
	idx := strings.Index(s, ":")
	if idx < 0 {
		return s, ""
	}
	return strings.TrimSpace(s[:idx]), strings.TrimSpace(s[idx+1:])
}

func parseTimeRange(s string) [2]int {
	s = strings.TrimSuffix(s, "s")
	parts := strings.SplitN(s, "-", 2)
	from, _ := strconv.Atoi(strings.TrimSpace(parts[0]))
	to, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
	return [2]int{from, to}
}

func parseRPS(value string, phase *Phase) {
	if strings.Contains(value, "-") {
		parts := strings.SplitN(value, "-", 2)
		phase.RPS, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
		phase.RPSEnd, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
	} else {
		phase.RPS, _ = strconv.Atoi(value)
	}
}

func parseDSLDurationSeconds(value string) int {
	value = strings.TrimSpace(value)
	if strings.HasSuffix(value, "s") {
		n, _ := strconv.Atoi(strings.TrimSuffix(value, "s"))
		return n
	}
	n, _ := strconv.Atoi(value)
	return n
}

func parseDSLDurationMs(value string) int {
	value = strings.TrimSpace(value)
	if strings.HasSuffix(value, "ms") {
		n, _ := strconv.Atoi(strings.TrimSuffix(value, "ms"))
		return n
	}
	if strings.HasSuffix(value, "s") {
		n, _ := strconv.Atoi(strings.TrimSuffix(value, "s"))
		return n * 1000
	}
	n, _ := strconv.Atoi(value)
	return n
}

func parseAssertIntoThresholds(expr string, thresholds *Thresholds) {
	parts := strings.Fields(expr)
	if len(parts) < 3 {
		return
	}
	metric := parts[0]
	value := parts[2]

	switch metric {
	case "p99":
		thresholds.MaxP99Ms = float64(parseDSLDurationMs(value))
	case "error_rate":
		rate, _ := strconv.ParseFloat(value, 64)
		thresholds.MaxErrorRate = rate
	}
}
