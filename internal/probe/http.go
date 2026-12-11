package probe

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func checkHTTP(ctx context.Context, target Target, parsed *url.URL) Output {
	out := Output{Name: target.Name, Target: target.URL, Protocol: parsed.Scheme}
	probeCtx, cancel := context.WithTimeout(ctx, target.Timeout)
	defer cancel()
	method := target.Method
	if method == "" {
		method = http.MethodGet
	}
	request, err := http.NewRequestWithContext(probeCtx, method, parsed.String(), nil)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	client := &http.Client{Timeout: target.Timeout}
	start := time.Now()
	response, err := client.Do(request)
	if err != nil {
		out.LatencyMS = float64(time.Since(start).Nanoseconds()) / float64(time.Millisecond)
		out.Error = err.Error()
		return out
	}
	defer response.Body.Close()
	out.StatusCode = response.StatusCode
	if response.TLS != nil && len(response.TLS.PeerCertificates) > 0 {
		setCertificate(&out, response.TLS.PeerCertificates[0])
	}
	body, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	out.LatencyMS = float64(time.Since(start).Nanoseconds()) / float64(time.Millisecond)
	if readErr != nil {
		out.Error = readErr.Error()
		return out
	}
	expectedStatus := target.ExpectedStatus
	if expectedStatus == 0 {
		expectedStatus = http.StatusOK
	}
	if response.StatusCode != expectedStatus {
		out.Error = fmt.Sprintf("unexpected HTTP status: got %d, want %d", response.StatusCode, expectedStatus)
		return out
	}
	if target.ExpectedBody != "" && !strings.Contains(string(body), target.ExpectedBody) {
		out.Error = fmt.Sprintf("response body does not contain %q", target.ExpectedBody)
		return out
	}
	if certificateExpiresWithin(out, target.TLSWarnDays) {
		out.Error = "TLS certificate expires within warning window"
		return out
	}
	out.Success = true
	return out
}

func tlsClient(conn net.Conn, serverName string) *tls.Conn {
	return tls.Client(conn, &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12})
}

func setCertificate(out *Output, cert *x509.Certificate) {
	out.TLSExpiresAt = cert.NotAfter.UTC().Format(time.RFC3339)
	out.TLSExpiresAtTime = cert.NotAfter
	out.TLSDaysRemaining = int(time.Until(cert.NotAfter).Hours() / 24)
}

func certificateExpiresWithin(out Output, days int) bool {
	return days > 0 && !out.TLSExpiresAtTime.IsZero() &&
		time.Until(out.TLSExpiresAtTime).Hours() <= float64(days)*24
}
