// Package probe provides the public API for checking network targets.
package probe

import (
	"context"
	"errors"
	"sort"
	"time"

	internal "github.com/LukasESO/portpulse/internal/probe"
)

// Target describes a TCP, HTTP, HTTPS, or TLS endpoint. URL must include its
// scheme, such as tcp://localhost:5432 or https://example.com/health.
type Target struct {
	Name           string        `json:"name,omitempty"`
	URL            string        `json:"url"`
	Method         string        `json:"method,omitempty"`
	ExpectedStatus int           `json:"expected_status,omitempty"`
	ExpectedBody   string        `json:"expected_body,omitempty"`
	Timeout        time.Duration `json:"-"`
	TLSWarnDays    int           `json:"tls_warn_days,omitempty"`
}

// Result contains the outcome of checking one target.
type Result struct {
	Name             string  `json:"name,omitempty"`
	Target           string  `json:"target"`
	Protocol         string  `json:"protocol"`
	Success          bool    `json:"success"`
	LatencyMS        float64 `json:"latency_ms"`
	StatusCode       int     `json:"status_code,omitempty"`
	TLSExpiresAt     string  `json:"tls_expires_at,omitempty"`
	TLSDaysRemaining int     `json:"tls_days_remaining,omitempty"`
	Error            string  `json:"error,omitempty"`
}

// Summary contains aggregate results and latency statistics.
type Summary struct {
	Total        int     `json:"total"`
	Passed       int     `json:"passed"`
	Failed       int     `json:"failed"`
	MinLatencyMS float64 `json:"min_latency_ms"`
	AverageMS    float64 `json:"average_latency_ms"`
	P95LatencyMS float64 `json:"p95_latency_ms"`
	MaxLatencyMS float64 `json:"max_latency_ms"`
}

// Options controls worker count and defaults applied to targets.
type Options struct {
	Concurrency int
	Timeout     time.Duration
	TLSWarnDays int
}

// RunAll checks all targets concurrently and returns results in input order.
// A non-nil error indicates invalid run-wide options; per-target failures are
// reported in the corresponding Result.
func RunAll(ctx context.Context, targets []Target, opts Options) ([]Result, Summary, error) {
	if ctx == nil {
		return nil, Summary{}, errors.New("context must not be nil")
	}
	if opts.Concurrency < 0 {
		return nil, Summary{}, errors.New("concurrency must not be negative")
	}
	if opts.TLSWarnDays < 0 {
		return nil, Summary{}, errors.New("TLS warning days must not be negative")
	}

	converted := make([]internal.Target, len(targets))
	for i, target := range targets {
		if target.TLSWarnDays < 0 {
			return nil, Summary{}, errors.New("target TLS warning days must not be negative")
		}
		timeout := target.Timeout
		if timeout <= 0 {
			timeout = opts.Timeout
		}
		if timeout <= 0 {
			timeout = 3 * time.Second
		}
		warnDays := target.TLSWarnDays
		if warnDays <= 0 {
			warnDays = opts.TLSWarnDays
		}
		converted[i] = internal.Target{
			Name: target.Name, URL: target.URL, Method: target.Method,
			ExpectedStatus: target.ExpectedStatus, ExpectedBody: target.ExpectedBody,
			Timeout: timeout, TLSWarnDays: warnDays,
		}
	}

	outputs, err := internal.Run(ctx, converted, opts.Concurrency)
	if err != nil {
		return nil, Summary{}, err
	}
	results := make([]Result, len(outputs))
	for i, output := range outputs {
		results[i] = Result{
			Name: output.Name, Target: output.Target, Protocol: output.Protocol,
			Success: output.Success, LatencyMS: output.LatencyMS,
			StatusCode: output.StatusCode, Error: output.Error,
			TLSExpiresAt: output.TLSExpiresAt, TLSDaysRemaining: output.TLSDaysRemaining,
		}
	}
	return results, summarize(results), nil
}

func summarize(results []Result) Summary {
	summary := Summary{Total: len(results)}
	latencies := make([]float64, 0, len(results))
	var total float64
	for _, result := range results {
		if result.Success {
			summary.Passed++
		} else {
			summary.Failed++
		}
		if result.LatencyMS > 0 {
			latencies = append(latencies, result.LatencyMS)
			total += result.LatencyMS
		}
	}
	if len(latencies) == 0 {
		return summary
	}
	minLatency, maxLatency := latencies[0], latencies[0]
	for _, latency := range latencies[1:] {
		if latency < minLatency {
			minLatency = latency
		}
		if latency > maxLatency {
			maxLatency = latency
		}
	}
	summary.MinLatencyMS = minLatency
	summary.MaxLatencyMS = maxLatency
	summary.AverageMS = total / float64(len(latencies))
	// p95 uses the nearest-rank definition: ceil(0.95*n).
	rank := (95*len(latencies) + 99) / 100
	sort.Float64s(latencies)
	summary.P95LatencyMS = latencies[rank-1]
	return summary
}
