package probe

import (
	"context"
	"net"
	"net/url"
	"time"
)

func checkTCP(ctx context.Context, target Target, parsed *url.URL) Output {
	out := Output{Name: target.Name, Target: target.URL, Protocol: "tcp"}
	address := parsed.Host
	if _, _, err := net.SplitHostPort(address); err != nil {
		out.Error = "TCP target must include a port"
		return out
	}
	probeCtx, cancel := context.WithTimeout(ctx, target.Timeout)
	defer cancel()
	start := time.Now()
	conn, err := (&net.Dialer{}).DialContext(probeCtx, "tcp", address)
	out.LatencyMS = float64(time.Since(start).Nanoseconds()) / float64(time.Millisecond)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	_ = conn.Close()
	out.Success = true
	return out
}

func checkTLS(ctx context.Context, target Target, parsed *url.URL) Output {
	out := Output{Name: target.Name, Target: target.URL, Protocol: "tls"}
	address := parsed.Host
	if _, _, err := net.SplitHostPort(address); err != nil {
		out.Error = "TLS target must include a port"
		return out
	}
	probeCtx, cancel := context.WithTimeout(ctx, target.Timeout)
	defer cancel()
	start := time.Now()
	conn, err := (&net.Dialer{}).DialContext(probeCtx, "tcp", address)
	if err != nil {
		out.LatencyMS = float64(time.Since(start).Nanoseconds()) / float64(time.Millisecond)
		out.Error = err.Error()
		return out
	}
	tlsConn := tlsClient(conn, parsed.Hostname())
	err = tlsConn.HandshakeContext(probeCtx)
	out.LatencyMS = float64(time.Since(start).Nanoseconds()) / float64(time.Millisecond)
	if err != nil {
		_ = tlsConn.Close()
		out.Error = err.Error()
		return out
	}
	defer tlsConn.Close()
	if state := tlsConn.ConnectionState(); len(state.PeerCertificates) > 0 {
		setCertificate(&out, state.PeerCertificates[0])
	}
	out.Success = out.TLSExpiresAt != ""
	if !out.Success {
		out.Error = "TLS peer did not present a certificate"
	} else if certificateExpiresWithin(out, target.TLSWarnDays) {
		out.Success = false
		out.Error = "TLS certificate expires within warning window"
	}
	return out
}
