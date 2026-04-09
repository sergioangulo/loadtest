package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strings"
)

type DataSource struct {
	headers []string
	rows    []map[string]string
}

func NewDataSourceFromCSV(content string) (*DataSource, error) {
	reader := csv.NewReader(strings.NewReader(content))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("invalid CSV: %w", err)
	}
	return buildDataSource(records)
}

func NewDataSourceFromFile(path string) (*DataSource, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read file %q: %w", path, err)
	}
	return NewDataSourceFromCSV(string(data))
}

func buildDataSource(records [][]string) (*DataSource, error) {
	if len(records) < 1 {
		return nil, fmt.Errorf("CSV is empty")
	}
	headers := trimAll(records[0])
	dataRows := records[1:]
	if len(dataRows) == 0 {
		return nil, fmt.Errorf("CSV has headers but no data rows")
	}
	rows := make([]map[string]string, 0, len(dataRows))
	for _, record := range dataRows {
		row := make(map[string]string, len(headers))
		for i, h := range headers {
			if i < len(record) {
				row[h] = strings.TrimSpace(record[i])
			}
		}
		rows = append(rows, row)
	}
	return &DataSource{headers: headers, rows: rows}, nil
}

func trimAll(fields []string) []string {
	result := make([]string, len(fields))
	for i, f := range fields {
		result[i] = strings.TrimSpace(f)
	}
	return result
}

func (ds *DataSource) Headers() []string { return ds.headers }

func (ds *DataSource) Len() int { return len(ds.rows) }

func (ds *DataSource) Row(index int) map[string]string {
	return ds.rows[index%len(ds.rows)]
}
