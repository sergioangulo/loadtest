package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestMCPServerInitialize(t *testing.T) {
	input := jsonrpcRequest(1, "initialize", json.RawMessage(`{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}`))
	output := runMCPServer(input)

	var resp jsonRPCResponse
	json.Unmarshal(output, &resp)

	if fmt.Sprintf("%v", resp.ID) != "1" {
		t.Errorf("expected id 1, got %v", resp.ID)
	}
	if resp.Error != nil {
		t.Errorf("unexpected error: %v", resp.Error)
	}
	result, _ := json.Marshal(resp.Result)
	if !strings.Contains(string(result), "loadtester") {
		t.Error("expected server info in initialize response")
	}
}

func TestMCPServerToolsList(t *testing.T) {
	input := jsonrpcRequest(1, "initialize", json.RawMessage(`{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}`))
	input = append(input, jsonrpcRequest(2, "tools/list", json.RawMessage(`{}`))...)
	output := runMCPServer(input)

	responses := parseMultipleResponses(output)
	if len(responses) < 2 {
		t.Fatalf("expected 2 responses, got %d", len(responses))
	}
	toolsResp := responses[1]
	result, _ := json.Marshal(toolsResp.Result)
	if !strings.Contains(string(result), "build_load_test") {
		t.Error("expected build_load_test tool in list")
	}
}

func TestMCPServerToolsCall(t *testing.T) {
	input := jsonrpcRequest(1, "initialize", json.RawMessage(`{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}`))
	input = append(input, jsonrpcRequest(2, "tools/call", json.RawMessage(`{"name":"guide","arguments":{}}`))...)
	output := runMCPServer(input)

	responses := parseMultipleResponses(output)
	if len(responses) < 2 {
		t.Fatalf("expected 2 responses, got %d", len(responses))
	}
	callResp := responses[1]
	result, _ := json.Marshal(callResp.Result)
	if !strings.Contains(string(result), "Load Tester") {
		t.Error("expected guide content in tool call response")
	}
}

func jsonrpcRequest(id int, method string, params json.RawMessage) []byte {
	req := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}
	data, _ := json.Marshal(req)
	return append(data, '\n')
}

func runMCPServer(input []byte) []byte {
	in := bytes.NewReader(input)
	var out bytes.Buffer
	server := NewMCPServer(in, &out)
	server.Run()
	return out.Bytes()
}

func parseMultipleResponses(data []byte) []jsonRPCResponse {
	var responses []jsonRPCResponse
	decoder := json.NewDecoder(bytes.NewReader(data))
	for decoder.More() {
		var resp jsonRPCResponse
		if err := decoder.Decode(&resp); err != nil {
			break
		}
		responses = append(responses, resp)
	}
	return responses
}
