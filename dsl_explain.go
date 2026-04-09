package main

import (
	"fmt"
	"strings"
)

func ExplainDSL(script string) string {
	scope := NewDSLScope()
	var out strings.Builder

	lines := strings.Split(script, "\n")
	for _, raw := range lines {
		resolved := scope.Resolve(raw)
		cmd := parseDSLLine(resolved)
		if cmd.Kind == "" {
			continue
		}
		explainCommand(cmd, scope, &out)
	}
	return out.String()
}

func explainCommand(cmd DSLCommand, scope *DSLScope, out *strings.Builder) {
	switch cmd.Kind {
	case "set":
		scope.Set(cmd.Key, cmd.Value)
		fmt.Fprintf(out, "[EXPLAIN] set %s = %q\n", cmd.Key, scope.Get(cmd.Key))
	case "request":
		fmt.Fprintf(out, "[EXPLAIN] %s %s\n", cmd.Method, cmd.Value)
	case "header":
		fmt.Fprintf(out, "[EXPLAIN]   header %s: %s\n", cmd.Key, cmd.Value)
	case "body":
		fmt.Fprintf(out, "[EXPLAIN]   body: %s\n", cmd.Value)
	case "expect_status":
		fmt.Fprintf(out, "[EXPLAIN]   expect_status: %s\n", cmd.Value)
	case "expect_body":
		fmt.Fprintf(out, "[EXPLAIN]   expect_body: %s\n", cmd.Value)
	case "phase":
		explainPhase(cmd.Value, out)
	case "timeout":
		fmt.Fprintf(out, "[EXPLAIN] timeout: %s\n", cmd.Value)
	case "think_time":
		fmt.Fprintf(out, "[EXPLAIN] think_time: %s\n", cmd.Value)
	case "connections":
		fmt.Fprintf(out, "[EXPLAIN] connections: %s\n", cmd.Value)
	case "assert":
		fmt.Fprintf(out, "[EXPLAIN] assert %s\n", cmd.Value)
	case "echo":
		fmt.Fprintf(out, "[EXPLAIN] echo: %s\n", cmd.Value)
	}
}

func explainPhase(value string, out *strings.Builder) {
	phase, err := parseDSLPhase(value)
	if err != nil {
		fmt.Fprintf(out, "[EXPLAIN] phase: (invalid) %s\n", value)
		return
	}
	rpsInfo := fmt.Sprintf("rps: %d", phase.RPS)
	if phase.RPSEnd > 0 {
		rpsInfo = fmt.Sprintf("rps: %d->%d", phase.RPS, phase.RPSEnd)
	}
	fmt.Fprintf(out, "[EXPLAIN] phase: %d-%ds, %s, dist: %s\n",
		phase.FromSecond, phase.ToSecond, rpsInfo, phase.Distribution)
}
