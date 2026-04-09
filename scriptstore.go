package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ScriptStore struct {
	dir string
}

func NewScriptStore(dir string) *ScriptStore {
	return &ScriptStore{dir: dir}
}

func (s *ScriptStore) Save(name, content string) error {
	if err := os.MkdirAll(s.dir, 0755); err != nil {
		return fmt.Errorf("failed to create scripts directory: %w", err)
	}
	return os.WriteFile(s.scriptPath(name), []byte(content), 0644)
}

func (s *ScriptStore) Load(name string) (string, error) {
	data, err := os.ReadFile(s.scriptPath(name))
	if err != nil {
		return "", fmt.Errorf("script %q not found: %w", name, err)
	}
	return string(data), nil
}

func (s *ScriptStore) List() ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to list scripts: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".lt") {
			continue
		}
		names = append(names, strings.TrimSuffix(entry.Name(), ".lt"))
	}
	return names, nil
}

func (s *ScriptStore) Delete(name string) error {
	return os.Remove(s.scriptPath(name))
}

func (s *ScriptStore) scriptPath(name string) string {
	return filepath.Join(s.dir, name+".lt")
}
