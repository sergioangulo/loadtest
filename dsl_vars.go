package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

type DSLScope struct {
	vars map[string]string
}

func NewDSLScope() *DSLScope {
	return &DSLScope{vars: make(map[string]string)}
}

func (s *DSLScope) Set(name, expression string) {
	s.vars[name] = evaluateDSLExpression(expression, s)
}

func (s *DSLScope) Get(name string) string {
	return s.vars[name]
}

func (s *DSLScope) Resolve(text string) string {
	return resolveDSLPlaceholders(text, s)
}

func buildDSLStamp() string {
	now := time.Now()
	return fmt.Sprintf("%s%03d", now.Format("20060102-150405"), now.Nanosecond()/1e6)
}

var placeholderPattern = regexp.MustCompile(`\{([^}]+)\}`)

func resolveDSLPlaceholders(text string, scope *DSLScope) string {
	return placeholderPattern.ReplaceAllStringFunc(text, func(match string) string {
		key := match[1 : len(match)-1]
		return resolveSinglePlaceholder(key, scope, match)
	})
}

func resolveSinglePlaceholder(key string, scope *DSLScope, fallback string) string {
	if key == "stamp" {
		return buildDSLStamp()
	}
	if strings.HasPrefix(key, "env:") {
		envKey := strings.TrimPrefix(key, "env:")
		return os.Getenv(envKey)
	}
	if val, ok := scope.vars[key]; ok {
		return val
	}
	return fallback
}

func evaluateDSLExpression(expr string, scope *DSLScope) string {
	parts := strings.Split(expr, "+")
	var result strings.Builder
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		result.WriteString(evaluateDSLToken(trimmed, scope))
	}
	return result.String()
}

func evaluateDSLToken(token string, scope *DSLScope) string {
	if isQuotedString(token) {
		return token[1 : len(token)-1]
	}
	if placeholderPattern.MatchString(token) {
		return resolveDSLPlaceholders(token, scope)
	}
	return token
}

func isQuotedString(s string) bool {
	return len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"'
}
