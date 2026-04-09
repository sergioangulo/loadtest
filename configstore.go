package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ConfigStore struct {
	dir string
}

func NewConfigStore(dir string) *ConfigStore {
	return &ConfigStore{dir: dir}
}

func (s *ConfigStore) Save(name string, config TestConfig) error {
	if err := os.MkdirAll(s.dir, 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}
	path := s.filePath(name)
	return os.WriteFile(path, data, 0644)
}

func (s *ConfigStore) Load(name string) (TestConfig, error) {
	path := s.filePath(name)
	data, err := os.ReadFile(path)
	if err != nil {
		return TestConfig{}, fmt.Errorf("config %q not found: %w", name, err)
	}
	var config TestConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return TestConfig{}, fmt.Errorf("failed to parse config %q: %w", name, err)
	}
	return config, nil
}

func (s *ConfigStore) List() ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to list configs: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		names = append(names, strings.TrimSuffix(entry.Name(), ".json"))
	}
	return names, nil
}

func (s *ConfigStore) Delete(name string) error {
	path := s.filePath(name)
	return os.Remove(path)
}

func (s *ConfigStore) filePath(name string) string {
	return filepath.Join(s.dir, name+".json")
}
