package checker

import (
	"context"
	"net/url"
	"strings"
	"time"
)

type AccessState int

const (
	StateOpen AccessState = iota
	StateHTTPBlocked
	StateTCPOnly
	StateTCPReset
	StateTLSFail
	StateTimeout
	StateUnreachable
)

func (s AccessState) String() string {
	names := [...]string{
		"open", "http-block", "tcp-only", "tcp-reset", "tls-fail", "timeout", "unreachable",
	}
	if int(s) >= len(names) {
		return "unknown"
	}
	return names[s]
}

type HTTPResult struct {
	StatusCode int
	TCPOk      bool
	TLSOk      bool
	Duration   time.Duration
	State      AccessState
	Detail     string
}

type CheckResult struct {
	URL        string `json:"url"`
	Category   string `json:"category"`
	State      string `json:"state"`
	StatusCode int    `json:"status_code,omitempty"`
	TCPOk      bool   `json:"tcp_ok"`
	TLSOk      bool   `json:"tls_ok,omitempty"`
	DurationMs int64  `json:"duration_ms"`
	TCPLatMs   int64  `json:"tcp_latency_ms,omitempty"`
	TLSLatMs   int64  `json:"tls_latency_ms,omitempty"`
	Detail     string `json:"detail,omitempty"`
	Retries    int    `json:"retries,omitempty"`
}

func (r CheckResult) Success() bool {
	return r.State == StateOpen.String() || r.State == StateHTTPBlocked.String()
}

type SiteChecker struct {
	clientPool *ClientPool
	tcpTimeout time.Duration
	tlsTimeout time.Duration
	maxRetries int
	userAgent  string
}

func NewSiteChecker(httpTimeout, tcpTimeout, tlsTimeout time.Duration, maxRetries int, userAgent string) *SiteChecker {
	return &SiteChecker{
		clientPool: NewClientPool(httpTimeout, tcpTimeout, tlsTimeout, userAgent),
		tcpTimeout: tcpTimeout,
		tlsTimeout: tlsTimeout,
		maxRetries: maxRetries,
		userAgent:  userAgent,
	}
}

func (sc *SiteChecker) Check(ctx context.Context, rawURL, category string) CheckResult {
	var result CheckResult

	for attempt := 0; attempt <= sc.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return result
			case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
			}
		}

		httpResult := sc.clientPool.DoHTTP(ctx, rawURL, sc.userAgent)
		result = CheckResult{
			URL:        rawURL,
			Category:   category,
			State:      httpResult.State.String(),
			StatusCode: httpResult.StatusCode,
			TCPOk:      httpResult.TCPOk,
			TLSOk:      httpResult.TLSOk,
			DurationMs: httpResult.Duration.Milliseconds(),
			Detail:     httpResult.Detail,
			Retries:    attempt,
		}

		if result.Success() {
			return result
		}

		if httpResult.State == StateTLSFail ||
			httpResult.State == StateUnreachable ||
			strings.Contains(httpResult.Detail, "invalid url") ||
			strings.Contains(httpResult.Detail, "no such host") {
			return result
		}
	}

	sc.probeDiagnostics(ctx, rawURL, &result)
	return result
}

func (sc *SiteChecker) probeDiagnostics(ctx context.Context, rawURL string, result *CheckResult) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return
	}

	host := parsed.Hostname()
	port := parsed.Port()
	if port == "" {
		if parsed.Scheme == "http" {
			port = "80"
		} else {
			port = "443"
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, sc.tcpTimeout+sc.tlsTimeout+2*time.Second)
	defer cancel()

	tcpLat, tcpOk := TCPProbe(probeCtx, host, port, sc.tcpTimeout)
	result.TCPOk = tcpOk
	result.TCPLatMs = tcpLat.Milliseconds()

	if !tcpOk {
		if tcpLat < sc.tcpTimeout-500*time.Millisecond {
			result.State = StateTCPReset.String()
			result.Detail = "TCP refused/reset"
		} else {
			result.State = StateTimeout.String()
			result.Detail = "TCP timeout"
		}
		return
	}

	if port == "443" {
		tlsLat, tlsOk := TLSProbe(probeCtx, host, port, sc.tcpTimeout, sc.tlsTimeout)
		result.TLSOk = tlsOk
		result.TLSLatMs = tlsLat.Milliseconds()

		if !tlsOk {
			result.State = StateTLSFail.String()
			result.Detail = "TLS handshake failed"
			return
		}
		result.State = StateTCPOnly.String()
		result.Detail = "TCP+TLS ok but HTTP blocked (DPI?)"
	} else {
		result.State = StateTCPOnly.String()
		result.Detail = "TCP ok but HTTP blocked"
	}
}
