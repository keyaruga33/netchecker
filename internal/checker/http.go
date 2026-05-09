package checker

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

type ClientPool struct {
	client *http.Client
}

func NewClientPool(httpTimeout, tcpTimeout, tlsTimeout time.Duration, userAgent string) *ClientPool {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   tcpTimeout,
			KeepAlive: 30 * time.Second,
			DualStack: true,
		}).DialContext,
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true,
		},
		TLSHandshakeTimeout:   tlsTimeout,
		ResponseHeaderTimeout: 10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		MaxIdleConns:          200,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
		DisableKeepAlives:     false,
		DisableCompression:    false,
	}

	return &ClientPool{
		client: &http.Client{
			Transport: transport,
			Timeout:   httpTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
	}
}

func (cp *ClientPool) DoHTTP(ctx context.Context, rawURL, userAgent string) *HTTPResult {
	start := time.Now()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return &HTTPResult{
			Duration: time.Since(start),
			State:    StateUnreachable,
			Detail:   fmt.Sprintf("invalid url: %s", err.Error()),
		}
	}

	req.Header = http.Header{
		"User-Agent":                {userAgent},
		"Accept":                    {"text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"},
		"Accept-Language":           {"en-US,en;q=0.5"},
		"Accept-Encoding":           {"gzip, deflate, br"},
		"Connection":                {"keep-alive"},
		"Upgrade-Insecure-Requests": {"1"},
		"Cache-Control":             {"max-age=0"},
	}

	resp, err := cp.client.Do(req)
	duration := time.Since(start)

	if err != nil {
		return classifyHTTPError(err, duration)
	}
	defer resp.Body.Close()

	io.Copy(io.Discard, io.LimitReader(resp.Body, 8192))

	result := &HTTPResult{
		StatusCode: resp.StatusCode,
		TCPOk:      true,
		TLSOk:      true,
		Duration:   duration,
		State:      StateOpen,
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 600 {
		result.State = StateHTTPBlocked
		result.Detail = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}

	return result
}

func classifyHTTPError(err error, duration time.Duration) *HTTPResult {
	result := &HTTPResult{Duration: duration}
	errStr := strings.ToLower(err.Error())

	switch {
	case strings.Contains(errStr, "certificate") ||
		strings.Contains(errStr, "x509") ||
		strings.Contains(errStr, "tls"):
		result.State = StateTLSFail
		result.Detail = err.Error()

	case strings.Contains(errStr, "timeout") ||
		strings.Contains(errStr, "deadline") ||
		strings.Contains(errStr, "context deadline"):
		result.State = StateTimeout
		result.Detail = "HTTP timeout"

	case strings.Contains(errStr, "connection reset") ||
		strings.Contains(errStr, "eof") ||
		strings.Contains(errStr, "connection refused") ||
		strings.Contains(errStr, "broken pipe"):
		result.State = StateTCPOnly
		result.Detail = "connection reset/refused"

	case strings.Contains(errStr, "no such host") ||
		strings.Contains(errStr, "dns"):
		result.State = StateUnreachable
		result.Detail = "DNS resolution failed"

	default:
		result.State = StateUnreachable
		result.Detail = err.Error()
	}

	return result
}
