package probe

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Target struct {
	Name           string
	URL            string
	Method         string
	ExpectedStatus int
	ExpectedBody   string
	Timeout        time.Duration
	TLSWarnDays    int
}

type Output struct {
	Name             string
	Target           string
	Protocol         string
	Success          bool
	LatencyMS        float64
	StatusCode       int
	TLSExpiresAt     string
	TLSExpiresAtTime time.Time
	TLSDaysRemaining int
	Error            string
}

// Run uses a bounded worker pool and keeps output order identical to input.
func Run(ctx context.Context, targets []Target, concurrency int) ([]Output, error) {
	if concurrency < 0 {
		return nil, fmt.Errorf("concurrency must not be negative")
	}
	if concurrency == 0 {
		concurrency = 20
	}
	if concurrency > len(targets) && len(targets) > 0 {
		concurrency = len(targets)
	}
	outputs := make([]Output, len(targets))
	if len(targets) == 0 {
		return outputs, nil
	}

	type job struct {
		index  int
		target Target
	}
	jobs := make(chan job, concurrency)
	var workers sync.WaitGroup
	workers.Add(concurrency)
	for range concurrency {
		go func() {
			defer workers.Done()
			for item := range jobs {
				outputs[item.index] = runOne(ctx, item.target)
			}
		}()
	}
	for i, target := range targets {
		jobs <- job{index: i, target: target}
	}
	close(jobs)
	workers.Wait()
	return outputs, nil
}

func runOne(ctx context.Context, target Target) Output {
	out := Output{Name: target.Name, Target: target.URL}
	parsed, err := url.Parse(target.URL)
	if err != nil || parsed.Host == "" {
		out.Error = "target must be a URL with a host"
		if err != nil {
			out.Error = err.Error()
		}
		return out
	}
	out.Protocol = strings.ToLower(parsed.Scheme)
	switch out.Protocol {
	case "tcp":
		return checkTCP(ctx, target, parsed)
	case "tls":
		return checkTLS(ctx, target, parsed)
	case "http", "https":
		return checkHTTP(ctx, target, parsed)
	default:
		out.Error = fmt.Sprintf("unsupported target scheme %q", parsed.Scheme)
		return out
	}
}
