package main

import (
	"crypto/tls"
	"math/rand"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

type ProgressEvent struct {
	CurrentSecond int `json:"current_second"`
	TotalSeconds  int `json:"total_seconds"`
	PhaseIndex    int `json:"phase_index"`
	TotalPhases   int `json:"total_phases"`
}

type WaitingEvent struct {
	Pending int `json:"pending"`
	Total   int `json:"total"`
}

type Runner struct {
	config       TestConfig
	collector    *Collector
	executor     *Executor
	onProgress   func(ProgressEvent)
	onWaiting    func(WaitingEvent)
	pending      sync.WaitGroup
	pendingCount int64
	totalFired   int64
	stopped      chan struct{}
	killed       int32
}

func NewRunner(config TestConfig) *Runner {
	maxConns := config.MaxConnsPerHost
	if maxConns <= 0 {
		maxConns = 1000
	}
	tlsConfig := &tls.Config{InsecureSkipVerify: config.TLS.InsecureSkipVerify}
	if config.TLS.CertFile != "" && config.TLS.KeyFile != "" {
		cert, err := tls.LoadX509KeyPair(config.TLS.CertFile, config.TLS.KeyFile)
		if err == nil {
			tlsConfig.Certificates = []tls.Certificate{cert}
		}
	}
	transport := &http.Transport{
		TLSClientConfig:     tlsConfig,
		MaxIdleConns:        maxConns,
		MaxIdleConnsPerHost: maxConns,
		IdleConnTimeout:     30 * time.Second,
	}
	timeout := time.Duration(config.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}
	return &Runner{
		config:    config,
		collector: NewCollector(),
		executor:  NewExecutor(client),
		stopped:   make(chan struct{}),
	}
}

func (r *Runner) Collector() *Collector {
	return r.collector
}

func (r *Runner) OnProgress(callback func(ProgressEvent)) {
	r.onProgress = callback
}

func (r *Runner) OnWaiting(callback func(WaitingEvent)) {
	r.onWaiting = callback
}

func (r *Runner) Stop() {
	close(r.stopped)
}

func (r *Runner) Kill() {
	atomic.StoreInt32(&r.killed, 1)
	select {
	case <-r.stopped:
	default:
		close(r.stopped)
	}
}

func (r *Runner) IsKilled() bool {
	return atomic.LoadInt32(&r.killed) == 1
}

func (r *Runner) isStopped() bool {
	select {
	case <-r.stopped:
		return true
	default:
		return false
	}
}

func (r *Runner) Run() {
	for phaseIndex, phase := range r.config.Phases {
		if r.isStopped() {
			break
		}
		r.runPhase(phaseIndex, phase)
	}
	if r.IsKilled() {
		return
	}
	r.waitForPending()
}

func (r *Runner) waitForPending() {
	total := int(atomic.LoadInt64(&r.totalFired))
	done := make(chan struct{})
	go func() {
		r.pending.Wait()
		close(done)
	}()

	for {
		select {
		case <-done:
			if r.onWaiting != nil {
				r.onWaiting(WaitingEvent{Pending: 0, Total: total})
			}
			return
		case <-time.After(500 * time.Millisecond):
			if r.onWaiting != nil {
				pending := int(atomic.LoadInt64(&r.pendingCount))
				r.onWaiting(WaitingEvent{Pending: pending, Total: total})
			}
		}
	}
}

func (r *Runner) runPhase(phaseIndex int, phase Phase) {
	durationSeconds := phase.ToSecond - phase.FromSecond
	for second := 0; second < durationSeconds; second++ {
		if r.isStopped() {
			return
		}
		absoluteSecond := phase.FromSecond + second
		currentPhase := phase
		if phase.Distribution == DistRamp {
			currentPhase.RPS = interpolateRPS(phase.RPS, phase.RPSEnd, second, durationSeconds)
			currentPhase.Distribution = DistUniform
		}
		r.runSecond(phaseIndex, absoluteSecond, currentPhase)
	}
}

func interpolateRPS(rpsStart, rpsEnd, currentSecond, totalSeconds int) int {
	if totalSeconds <= 1 {
		return rpsStart
	}
	ratio := float64(currentSecond) / float64(totalSeconds-1)
	rps := float64(rpsStart) + ratio*float64(rpsEnd-rpsStart)
	result := int(rps + 0.5)
	if result < 1 {
		return 1
	}
	return result
}

func (r *Runner) emitProgress(phaseIndex, absoluteSecond int) {
	if r.onProgress == nil {
		return
	}
	r.onProgress(ProgressEvent{
		CurrentSecond: absoluteSecond,
		TotalSeconds:  totalDurationFromConfig(r.config),
		PhaseIndex:    phaseIndex,
		TotalPhases:   len(r.config.Phases),
	})
}

func totalDurationFromConfig(config TestConfig) int {
	maxSec := 0
	for _, p := range config.Phases {
		if p.ToSecond > maxSec {
			maxSec = p.ToSecond
		}
	}
	return maxSec
}

func (r *Runner) pickRequest(index int) RequestConfig {
	requests := r.config.Requests
	if len(requests) == 0 {
		return r.config.Request
	}
	return requests[index%len(requests)]
}

func (r *Runner) runSecond(phaseIndex, absoluteSecond int, phase Phase) {
	start := time.Now()
	r.emitProgress(phaseIndex, absoluteSecond)
	offsets := computeOffsets(phase.RPS, phase.Distribution)

	r.pending.Add(phase.RPS)
	atomic.AddInt64(&r.pendingCount, int64(phase.RPS))
	atomic.AddInt64(&r.totalFired, int64(phase.RPS))
	for i, offset := range offsets {
		go func(delay time.Duration, reqIdx int) {
			defer r.pending.Done()
			defer atomic.AddInt64(&r.pendingCount, -1)
			time.Sleep(delay)
			if r.config.ThinkTimeMs > 0 {
				time.Sleep(time.Duration(r.config.ThinkTimeMs) * time.Millisecond)
			}
			r.executeIteration(reqIdx, phaseIndex, absoluteSecond)
		}(offset, i)
	}

	elapsed := time.Since(start)
	if elapsed < time.Second {
		time.Sleep(time.Second - elapsed)
	}
}

func (r *Runner) executeIteration(iterIndex, phaseIndex, secondIndex int) {
	if r.config.Process == nil {
		reqConfig := r.pickRequest(iterIndex)
		result := r.executor.Execute(reqConfig, phaseIndex, secondIndex)
		r.collector.Add(result)
		return
	}
	process := *r.config.Process
	if r.config.DataSource != nil {
		vars := r.config.DataSource.Row(iterIndex)
		process = process.ResolveWith(vars)
	}
	results := r.executor.ExecuteProcess(process, phaseIndex, secondIndex)
	for _, result := range results {
		r.collector.Add(result)
	}
}

func computeOffsets(rps int, distribution Distribution) []time.Duration {
	offsets := make([]time.Duration, rps)

	switch distribution {
	case DistUniform:
		interval := time.Second / time.Duration(rps)
		for i := 0; i < rps; i++ {
			offsets[i] = time.Duration(i) * interval
		}
	case DistRandom:
		for i := 0; i < rps; i++ {
			offsets[i] = time.Duration(rand.Int63n(int64(time.Second)))
		}
	case DistBurst:
		for i := 0; i < rps; i++ {
			offsets[i] = 0
		}
	default:
		interval := time.Second / time.Duration(rps)
		for i := 0; i < rps; i++ {
			offsets[i] = time.Duration(i) * interval
		}
	}

	return offsets
}

func maxDuration(durations []time.Duration) time.Duration {
	var maxVal time.Duration
	for _, d := range durations {
		if d > maxVal {
			maxVal = d
		}
	}
	return maxVal
}
