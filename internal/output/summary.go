package output

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"netchecker/internal/checker"
)

func PrintStats(emoji, label string, count, total int) {
	color := fgGreen
	if emoji == "❌" {
		color = fgRed
	}

	fmt.Printf("\n  %s%s╔══════════════════════════════════════════════════════════╗%s\n", bold, color, reset)
	fmt.Printf("  %s%s║  %s  %s  ·  %d / %d sites%s\n", bold, color, emoji, label, count, total, reset)
	fmt.Printf("  %s%s╚══════════════════════════════════════════════════════════╝%s\n", bold, color, reset)
}

func PrintCategoryBlock(cat string, results []checker.CheckResult, showSuccess bool) {
	var filtered []checker.CheckResult
	for _, r := range results {
		if r.Success() == showSuccess {
			filtered = append(filtered, r)
		}
	}
	if len(filtered) == 0 {
		return
	}

	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].DurationMs < filtered[j].DurationMs
	})

	fmt.Printf("\n    %s◈ %s%s  %s(%d)%s\n", bold, cat, reset, fgGray, len(filtered), reset)

	for _, r := range filtered {
		badge := StateBadge(r)
		extra := buildExtraInfo(r)
		dur := DurationBadge(r.DurationMs)

		fmt.Printf("      %s%-40s%s  %s%s  %s\n",
			fgWhite, TruncateURL(r.URL, 38), reset,
			badge, extra,
			dur,
		)
	}
}

func buildExtraInfo(r checker.CheckResult) string {
	var parts []string
	if r.Retries > 0 {
		parts = append(parts, fmt.Sprintf("%sretry:%d%s", fgGray, r.Retries, reset))
	}
	if r.TCPLatMs > 0 {
		parts = append(parts, fmt.Sprintf("%stcp:%dms%s", fgGray, r.TCPLatMs, reset))
	}
	if r.TLSLatMs > 0 {
		parts = append(parts, fmt.Sprintf("%stls:%dms%s", fgGray, r.TLSLatMs, reset))
	}
	if r.Detail != "" && !r.Success() {
		parts = append(parts, fmt.Sprintf("%s(%s)%s", fgGray, r.Detail, reset))
	}
	return strings.Join(parts, " ")
}

func SaveJSON(path string, results []checker.CheckResult) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create JSON file: %w", err)
	}
	defer f.Close()

	encoder := json.NewEncoder(f)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(results); err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}

	fmt.Printf("\n  %s📄 Saved → %s%s\n", fgGray, path, reset)
	return nil
}

func PrintFinalStats(total, successCount int, duration time.Duration) {
	fmt.Println()
	fmt.Println(Cb(fgCyan, "  ┌─────────────────────────────────────────────────┐"))
	fmt.Println(Cb(fgCyan, "  │               📊  Final Statistics              │"))
	fmt.Println(Cb(fgCyan, "  └─────────────────────────────────────────────────┘"))
	fmt.Printf("  %sTotal:%s %d  %sAccessible:%s %s%d (%.1f%%)%s  %sBlocked:%s %s%d%s  %sDuration:%s %v\n",
		fgGray, reset, total,
		fgGray, reset, fgGreen, successCount, float64(successCount)/float64(total)*100, reset,
		fgGray, reset, fgRed, total-successCount, reset,
		fgGray, reset, duration.Round(time.Millisecond),
	)
	fmt.Println()
}
