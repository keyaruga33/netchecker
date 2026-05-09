package output

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"netchecker/internal/checker"
)

const (
	reset    = "\033[0m"
	bold     = "\033[1m"
	fgRed    = "\033[31m"
	fgGreen  = "\033[32m"
	fgYellow = "\033[33m"
	fgCyan   = "\033[36m"
	fgGray   = "\033[90m"
	fgBlack  = "\033[30m"
	fgWhite  = "\033[37m"
	bgGreen  = "\033[42m"
	bgYellow = "\033[43m"
	bgRed    = "\033[41m"
)

type ProgressTracker struct {
	doneCount atomic.Int64
	total     int
	mu        sync.Mutex
	lastURL   string
}

func NewProgressTracker(total int) *ProgressTracker {
	return &ProgressTracker{total: total}
}

func (pt *ProgressTracker) Increment(currentURL string) {
	pt.mu.Lock()
	pt.lastURL = currentURL
	pt.mu.Unlock()
	pt.doneCount.Add(1)
}

func (pt *ProgressTracker) ProgressBar() string {
	done := int(pt.doneCount.Load())

	const barLen = 30
	filled := int(float64(barLen) * float64(done) / float64(pt.total))
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barLen-filled)
	pct := float64(done) / float64(pt.total) * 100

	pt.mu.Lock()
	current := TruncateURL(pt.lastURL, 38)
	pt.mu.Unlock()

	return fmt.Sprintf("\r  %s[%s]%s %s%.1f%%%s %s%d/%d%s  %s%s%s",
		fgCyan, bar, reset,
		bold+fgCyan, pct, reset,
		fgGray, done, pt.total, reset,
		fgGray, current, reset,
	)
}

func PrintBanner() {
	fmt.Println()
	fmt.Println(Cb(fgCyan, "  ╔══════════════════════════════════════════════════════╗"))
	fmt.Println(Cb(fgCyan, "  ║       🌐  Site Accessibility Checker v1.0            ║"))
	fmt.Println(Cb(fgCyan, "  ║ HTTP-test · Word in white list network · Live output ║"))
	fmt.Println(Cb(fgCyan, "  ╚══════════════════════════════════════════════════════╝"))
	fmt.Println()
}

func TruncateURL(u string, max int) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	if len(u) > max {
		return u[:max-1] + "…"
	}
	return u
}

func C(color, text string) string  { return color + text + reset }
func Cb(color, text string) string { return bold + color + text + reset }

func StateBadge(r checker.CheckResult) string {
	if r.Success() {
		if r.StatusCode > 0 {
			color := bgGreen
			if r.StatusCode >= 400 {
				color = bgYellow
			}
			return fmt.Sprintf("%s%s %3d %s", color, fgBlack, r.StatusCode, reset)
		}
		return fmt.Sprintf("%s%s  OK  %s", bgGreen, fgBlack, reset)
	}
	return fmt.Sprintf("%s%s %-10s%s", bgRed, fgWhite, r.State, reset)
}

func DurationBadge(ms int64) string {
	switch {
	case ms < 1000:
		return fmt.Sprintf("%s%4dms%s", fgGreen, ms, reset)
	case ms < 3000:
		return fmt.Sprintf("%s%4dms%s", fgYellow, ms, reset)
	default:
		return fmt.Sprintf("%s%4dms%s", fgRed, ms, reset)
	}
}

func FgGray() string { return fgGray }
func FgCyan() string { return fgCyan }
func Reset() string  { return reset }

func RunProgressDisplay(done <-chan struct{}, pt *ProgressTracker, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			fmt.Print(pt.ProgressBar())
		}
	}
}
