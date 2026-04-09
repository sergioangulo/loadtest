package main

import (
	"sort"
	"sync"
	"time"
)

type SecondStats struct {
	SecondIndex   int           `json:"second_index"`
	TotalRequests int           `json:"total_requests"`
	ErrorCount    int           `json:"error_count"`
	AvgLatency    time.Duration `json:"avg_latency"`
	MinLatency    time.Duration `json:"min_latency"`
	MaxLatency    time.Duration `json:"max_latency"`
}

type Collector struct {
	mu      sync.Mutex
	results []RequestResult
}

func NewCollector() *Collector {
	return &Collector{}
}

func (c *Collector) Add(result RequestResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.results = append(c.results, result)
}

func (c *Collector) TotalRequests() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.results)
}

func (c *Collector) Results() []RequestResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	copied := make([]RequestResult, len(c.results))
	copy(copied, c.results)
	return copied
}

func (c *Collector) ErrorRate() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.results) == 0 {
		return 0
	}
	errors := 0
	for _, r := range c.results {
		if isError(r) {
			errors++
		}
	}
	return float64(errors) / float64(len(c.results))
}

func (c *Collector) Percentile(p int) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.results) == 0 {
		return 0
	}
	latencies := make([]time.Duration, len(c.results))
	for i, r := range c.results {
		latencies[i] = r.Latency
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })

	index := (p*len(latencies))/100 - 1
	if index < 0 {
		index = 0
	}
	if index >= len(latencies) {
		index = len(latencies) - 1
	}
	return latencies[index]
}

func (c *Collector) StatusCodeDistribution() map[int]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	dist := make(map[int]int)
	for _, r := range c.results {
		dist[r.StatusCode]++
	}
	return dist
}

func (c *Collector) PerSecondStats() []SecondStats {
	c.mu.Lock()
	defer c.mu.Unlock()

	buckets := make(map[int][]RequestResult)
	for _, r := range c.results {
		buckets[r.SecondIndex] = append(buckets[r.SecondIndex], r)
	}

	maxSecond := 0
	for s := range buckets {
		if s > maxSecond {
			maxSecond = s
		}
	}

	stats := make([]SecondStats, maxSecond+1)
	for s := 0; s <= maxSecond; s++ {
		results, exists := buckets[s]
		if !exists {
			stats[s] = SecondStats{SecondIndex: s}
			continue
		}

		var totalLatency time.Duration
		minLat := time.Duration(1<<63 - 1)
		var maxLat time.Duration
		errorCount := 0

		for _, r := range results {
			totalLatency += r.Latency
			if r.Latency < minLat {
				minLat = r.Latency
			}
			if r.Latency > maxLat {
				maxLat = r.Latency
			}
			if isError(r) {
				errorCount++
			}
		}

		stats[s] = SecondStats{
			SecondIndex:   s,
			TotalRequests: len(results),
			ErrorCount:    errorCount,
			AvgLatency:    totalLatency / time.Duration(len(results)),
			MinLatency:    minLat,
			MaxLatency:    maxLat,
		}
	}

	return stats
}

type ErrorCategorySummary struct {
	Count        int      `json:"count"`
	SampleBodies []string `json:"sample_bodies"`
	SampleErrors []string `json:"sample_errors"`
}

const maxSamplesPerCategory = 3

func (c *Collector) ErrorCategoryDistribution() map[string]*ErrorCategorySummary {
	c.mu.Lock()
	defer c.mu.Unlock()
	dist := make(map[string]*ErrorCategorySummary)
	for _, r := range c.results {
		if r.ErrorCategory == "" {
			continue
		}
		summary, exists := dist[r.ErrorCategory]
		if !exists {
			summary = &ErrorCategorySummary{}
			dist[r.ErrorCategory] = summary
		}
		summary.Count++
		if r.ResponseBody != "" && len(summary.SampleBodies) < maxSamplesPerCategory {
			summary.SampleBodies = append(summary.SampleBodies, r.ResponseBody)
		}
		if r.Error != "" && len(summary.SampleErrors) < maxSamplesPerCategory {
			summary.SampleErrors = append(summary.SampleErrors, r.Error)
		}
	}
	return dist
}

type StepAssertionSummary struct {
	Count        int      `json:"count"`
	SampleErrors []string `json:"sample_errors"`
}

func (c *Collector) AssertionFailuresByStep() map[string]*StepAssertionSummary {
	c.mu.Lock()
	defer c.mu.Unlock()
	dist := make(map[string]*StepAssertionSummary)
	for _, r := range c.results {
		if r.StepLabel == "" || len(r.AssertionFailures) == 0 {
			continue
		}
		summary, exists := dist[r.StepLabel]
		if !exists {
			summary = &StepAssertionSummary{}
			dist[r.StepLabel] = summary
		}
		summary.Count++
		for _, msg := range r.AssertionFailures {
			if len(summary.SampleErrors) < maxSamplesPerCategory {
				summary.SampleErrors = append(summary.SampleErrors, msg)
			}
		}
	}
	return dist
}

func isError(r RequestResult) bool {
	return r.Error != "" || r.StatusCode >= 400
}
