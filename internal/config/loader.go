package config

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/LukasESO/portpulse/pkg/probe"
)

type file struct {
	Targets []targetSpec `json:"targets"`
}

type targetSpec struct {
	Name           string `json:"name"`
	URL            string `json:"url"`
	Method         string `json:"method"`
	Timeout        string `json:"timeout"`
	ExpectedStatus int    `json:"expected_status"`
	ExpectedBody   string `json:"expected_body"`
	TLSWarnDays    int    `json:"tls_warn_days"`
}

// Load reads optional JSON targets and appends targets provided on the command
// line. The returned order is deterministic: config entries, then CLI entries.
func Load(path string, arguments []string) ([]probe.Target, error) {
	targets := make([]probe.Target, 0)
	if path != "" {
		input, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open config: %w", err)
		}
		defer input.Close()
		decoder := json.NewDecoder(input)
		decoder.DisallowUnknownFields()
		var config file
		if err := decoder.Decode(&config); err != nil {
			return nil, fmt.Errorf("decode config: %w", err)
		}
		var trailing any
		if err := decoder.Decode(&trailing); err != io.EOF {
			return nil, fmt.Errorf("decode config: expected a single JSON value")
		}
		for i, entry := range config.Targets {
			target, err := parseTarget(entry.Name, entry.URL)
			if err != nil {
				return nil, fmt.Errorf("config target %d: %w", i+1, err)
			}
			target.Method = entry.Method
			target.ExpectedStatus = entry.ExpectedStatus
			target.ExpectedBody = entry.ExpectedBody
			if entry.TLSWarnDays < 0 {
				return nil, fmt.Errorf("config target %d: tls_warn_days must not be negative", i+1)
			}
			target.TLSWarnDays = entry.TLSWarnDays
			if entry.Timeout != "" {
				target.Timeout, err = time.ParseDuration(entry.Timeout)
				if err != nil || target.Timeout <= 0 {
					return nil, fmt.Errorf("config target %d: timeout must be a positive duration", i+1)
				}
			}
			targets = append(targets, target)
		}
	}
	for _, raw := range arguments {
		target, err := parseTarget("", raw)
		if err != nil {
			return nil, err
		}
		targets = append(targets, target)
	}
	return targets, nil
}

func parseTarget(name, raw string) (probe.Target, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return probe.Target{}, fmt.Errorf("invalid target %q: expected scheme://host", raw)
	}
	scheme := strings.ToLower(parsed.Scheme)
	switch scheme {
	case "tcp", "tls":
		if parsed.Port() == "" {
			return probe.Target{}, fmt.Errorf("invalid target %q: %s target must include a port", raw, scheme)
		}
	case "http", "https":
		if parsed.Hostname() == "" {
			return probe.Target{}, fmt.Errorf("invalid target %q: host is required", raw)
		}
	default:
		return probe.Target{}, fmt.Errorf("invalid target %q: unsupported scheme %q", raw, parsed.Scheme)
	}
	if name == "" {
		name = parsed.Host
	}
	return probe.Target{Name: name, URL: raw}, nil
}
