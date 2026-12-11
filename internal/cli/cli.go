package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/LukasESO/portpulse/internal/config"
	"github.com/LukasESO/portpulse/pkg/probe"
)

const exampleConfig = `{
  "targets": [
    {
      "name": "local-api",
      "url": "https://localhost:8443/health",
      "timeout": "3s",
      "expected_status": 200,
      "expected_body": "ok",
      "tls_warn_days": 14
    },
    {
      "name": "database",
      "url": "tcp://localhost:5432",
      "timeout": "1s"
    }
  ]
}
`

// Run executes the CLI and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "wait":
		return runWait(args[1:], stdout, stderr)
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "read targets from JSON file")
	timeout := flags.Duration("timeout", 3*time.Second, "default timeout per target")
	concurrency := flags.Int("concurrency", 20, "maximum concurrent probes")
	jsonOutput := flags.Bool("json", false, "write machine-readable JSON")
	tlsWarnDays := flags.Int("tls-warn-days", 0, "fail if a TLS certificate expires within this many days")
	method := flags.String("method", "", "HTTP method (default GET)")
	expectedStatus := flags.Int("expected-status", 0, "expected HTTP status code (default 200)")
	expectedBody := flags.String("expected-body", "", "required substring in the HTTP response body")
	if err := flags.Parse(interleaveFlags(args, map[string]bool{"json": true})); err != nil {
		return 2
	}
	if *timeout <= 0 || *concurrency <= 0 || *tlsWarnDays < 0 ||
		(*expectedStatus != 0 && (*expectedStatus < 100 || *expectedStatus > 599)) {
		fmt.Fprintln(stderr, "timeout and concurrency must be positive; TLS warning days must not be negative and expected-status must be 100-599")
		return 2
	}
	targets, err := config.Load(*configPath, flags.Args())
	if err != nil {
		fmt.Fprintf(stderr, "portpulse: %v\n", err)
		return 2
	}
	if len(targets) == 0 {
		fmt.Fprintln(stderr, "portpulse: provide at least one target or --config")
		return 2
	}
	for i := range targets {
		if targets[i].Method == "" {
			targets[i].Method = *method
		}
		if targets[i].ExpectedStatus == 0 {
			targets[i].ExpectedStatus = *expectedStatus
		}
		if targets[i].ExpectedBody == "" {
			targets[i].ExpectedBody = *expectedBody
		}
	}
	results, summary, err := probe.RunAll(context.Background(), targets, probe.Options{
		Concurrency: *concurrency, Timeout: *timeout, TLSWarnDays: *tlsWarnDays,
	})
	if err != nil {
		fmt.Fprintf(stderr, "portpulse: %v\n", err)
		return 2
	}
	if *jsonOutput {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(struct {
			Results []probe.Result `json:"results"`
			Summary probe.Summary  `json:"summary"`
		}{results, summary}); err != nil {
			fmt.Fprintf(stderr, "portpulse: write JSON: %v\n", err)
			return 2
		}
	} else {
		for _, result := range results {
			label := result.Name
			if label == "" {
				label = result.Target
			}
			state := "PASS"
			if !result.Success {
				state = "FAIL"
			}
			fmt.Fprintf(stdout, "%-4s %-20s %7.2f ms", state, label, result.LatencyMS)
			if result.StatusCode != 0 {
				fmt.Fprintf(stdout, " HTTP %d", result.StatusCode)
			}
			if result.TLSExpiresAt != "" {
				fmt.Fprintf(stdout, " TLS expires %s (%d days)", result.TLSExpiresAt, result.TLSDaysRemaining)
			}
			if result.Error != "" {
				fmt.Fprintf(stdout, " - %s", result.Error)
			}
			fmt.Fprintln(stdout)
		}
		fmt.Fprintf(stdout, "Total: %d  Passed: %d  Failed: %d  Min/Avg/P95/Max: %.2f/%.2f/%.2f/%.2f ms\n",
			summary.Total, summary.Passed, summary.Failed, summary.MinLatencyMS,
			summary.AverageMS, summary.P95LatencyMS, summary.MaxLatencyMS)
	}
	if summary.Failed > 0 {
		return 1
	}
	return 0
}

func runWait(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("wait", flag.ContinueOnError)
	flags.SetOutput(stderr)
	timeout := flags.Duration("timeout", 30*time.Second, "maximum time to wait")
	interval := flags.Duration("interval", 500*time.Millisecond, "time between attempts")
	probeTimeout := flags.Duration("probe-timeout", 3*time.Second, "timeout for each probe attempt")
	if err := flags.Parse(interleaveFlags(args, nil)); err != nil {
		return 2
	}
	if *timeout <= 0 || *interval <= 0 || *probeTimeout <= 0 {
		fmt.Fprintln(stderr, "timeout, interval, and probe-timeout must be positive")
		return 2
	}
	if flags.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: portpulse wait <target> [--timeout 30s] [--interval 500ms]")
		return 2
	}
	targets, err := config.Load("", flags.Args())
	if err != nil {
		fmt.Fprintf(stderr, "portpulse: %v\n", err)
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for {
		results, _, runErr := probe.RunAll(ctx, targets, probe.Options{
			Concurrency: 1, Timeout: *probeTimeout,
		})
		if runErr != nil {
			fmt.Fprintf(stderr, "portpulse: %v\n", runErr)
			return 2
		}
		if len(results) == 1 && results[0].Success {
			fmt.Fprintf(stdout, "READY %s\n", targets[0].URL)
			return 0
		}
		select {
		case <-ctx.Done():
			fmt.Fprintf(stderr, "TIMEOUT waiting for %s\n", targets[0].URL)
			return 1
		case <-ticker.C:
		}
	}
}

func runInit(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "usage: portpulse init")
		return 2
	}
	file, err := os.OpenFile("portpulse.json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		fmt.Fprintf(stderr, "portpulse: create portpulse.json: %v\n", err)
		return 1
	}
	if _, err := io.WriteString(file, exampleConfig); err != nil {
		_ = file.Close()
		fmt.Fprintf(stderr, "portpulse: write portpulse.json: %v\n", err)
		return 1
	}
	if err := file.Close(); err != nil {
		fmt.Fprintf(stderr, "portpulse: close portpulse.json: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "Created portpulse.json")
	return 0
}

// interleaveFlags lets the standard flag package accept flags both before and
// after positional targets, matching common CLI usage.
func interleaveFlags(args []string, booleans map[string]bool) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		flags = append(flags, arg)
		name := strings.TrimLeft(arg, "-")
		if equal := strings.IndexByte(name, '='); equal >= 0 {
			continue
		}
		if booleans[name] {
			continue
		}
		if i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(flags, positional...)
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `Usage:
  portpulse check [targets...] [--config targets.json] [--timeout 3s] [--concurrency 20] [--json]
  portpulse wait <target> [--timeout 30s] [--interval 500ms]
  portpulse init`)
}
