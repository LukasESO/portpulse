package probe_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LukasESO/portpulse/pkg/probe"
)

func TestRunAllTCPAndHTTP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			_ = conn.Close()
		}
	}()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "service healthy")
	}))
	defer server.Close()

	targets := []probe.Target{
		{Name: "tcp", URL: "tcp://" + listener.Addr().String()},
		{Name: "http", URL: server.URL, ExpectedStatus: http.StatusOK, ExpectedBody: "healthy"},
	}
	results, summary, err := probe.RunAll(context.Background(), targets, probe.Options{
		Concurrency: 2, Timeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || !results[0].Success || !results[1].Success {
		t.Fatalf("unexpected results: %+v", results)
	}
	if results[0].Target != targets[0].URL || results[1].Target != targets[1].URL {
		t.Fatalf("results are not in target order: %+v", results)
	}
	if results[0].LatencyMS <= 0 || results[1].LatencyMS <= 0 {
		t.Fatalf("expected measured latency, got %+v", results)
	}
	if summary.Total != 2 || summary.Passed != 2 || summary.Failed != 0 ||
		summary.MinLatencyMS <= 0 || summary.MaxLatencyMS < summary.MinLatencyMS ||
		summary.P95LatencyMS < summary.MinLatencyMS {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}

func TestRunAllHTTPSAndStatusFailures(t *testing.T) {
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "secure")
	}))
	defer tlsServer.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	results, summary, err := probe.RunAll(context.Background(), []probe.Target{
		{URL: tlsServer.URL},
		{URL: server.URL, ExpectedStatus: http.StatusOK},
	}, probe.Options{Concurrency: 2, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Success || results[0].Error == "" {
		t.Fatalf("untrusted local TLS certificate should fail validation: %+v", results[0])
	}
	if results[1].Success || results[1].StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("unexpected HTTP status result: %+v", results[1])
	}
	if summary.Failed != 2 || summary.Passed != 0 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}

func TestRunAllRejectsNegativeConcurrency(t *testing.T) {
	_, _, err := probe.RunAll(context.Background(), nil, probe.Options{Concurrency: -1})
	if err == nil {
		t.Fatal("expected invalid concurrency error")
	}
}
