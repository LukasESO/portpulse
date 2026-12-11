# portpulse

`portpulse` is a zero-dependency Go CLI and library for checking TCP ports,
HTTP/HTTPS endpoints, and TLS certificates concurrently. It prints a concise
terminal summary or stable JSON suitable for CI pipelines.

## Install

```sh
go install github.com/LukasESO/portpulse/cmd/portpulse@latest
```

To use the Go library, add its package to your module:

```sh
go get github.com/LukasESO/portpulse/pkg/probe
```

## CLI

Check one or more targets (flags can appear before or after targets):

```sh
portpulse check tcp://localhost:5432 https://api.example.com/health \
  --timeout 3s --concurrency 20 --method GET \
  --expected-status 200 --expected-body healthy
portpulse check --config portpulse.json --json
```

Supported target schemes are `tcp://host:port`, `tls://host:port`,
`http://host[:port]/path`, and `https://host[:port]/path`. HTTP checks default
to `GET` and expect status `200`. The optional `expected_body` checks for a
substring in the response (up to 1 MiB). HTTPS and TLS checks verify
certificates using Go's standard trust store and report the certificate
expiration. `tls_warn_days` makes a check fail when the certificate expires
within that window.

`portpulse.json` format:

```json
{
  "targets": [
    {
      "name": "public-api",
      "url": "https://api.example.com/health",
      "timeout": "3s",
      "method": "GET",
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
```

Wait for a service to become available, suitable for scripts and CI:

```sh
portpulse wait tcp://localhost:5432 --timeout 30s --interval 500ms
```

Create a sample config in the current directory with `portpulse init`.
Checks exit with code `1` when at least one target fails and `0` when all pass;
usage and configuration errors exit with code `2`.

## Go library

```go
targets := []probe.Target{
    {Name: "database", URL: "tcp://localhost:5432"},
    {
        Name: "api", URL: "https://api.example.com/health",
        ExpectedStatus: 200, ExpectedBody: "ok",
    },
}
results, summary, err := probe.RunAll(ctx, targets, probe.Options{
    Concurrency: 20,
    Timeout:     3 * time.Second,
})
```

The public API is in `github.com/LukasESO/portpulse/pkg/probe`. It uses only
the Go standard library.

## Development

```sh
gofmt -w $(find . -name '*.go')
go vet ./...
go test -race ./...
go build ./cmd/portpulse
```

Licensed under the MIT License; see [LICENSE](LICENSE).
