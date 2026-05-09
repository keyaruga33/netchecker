package checker

import (
	"context"
	"crypto/tls"
	"net"
	"time"
)

func TCPProbe(ctx context.Context, host, port string, timeout time.Duration) (time.Duration, bool) {
	start := time.Now()

	dialer := &net.Dialer{
		Timeout:   timeout,
		KeepAlive: -1,
	}

	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	latency := time.Since(start)

	if err != nil {
		return latency, false
	}
	conn.Close()

	return latency, true
}

func TLSProbe(ctx context.Context, host, port string, tcpTimeout, tlsTimeout time.Duration) (time.Duration, bool) {
	start := time.Now()

	dialer := &net.Dialer{
		Timeout:   tcpTimeout,
		KeepAlive: -1,
	}

	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return time.Since(start), false
	}

	tlsConn := tls.Client(conn, &tls.Config{
		ServerName:         host,
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true,
	})

	deadline := time.Now().Add(tlsTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	conn.SetDeadline(deadline)

	err = tlsConn.Handshake()
	tlsConn.Close()

	return time.Since(start), err == nil
}
