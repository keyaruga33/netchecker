package main

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"netchecker/internal/checker"
	"netchecker/internal/config"
	"netchecker/internal/domain"
	"netchecker/internal/output"
)

func main() {
	cfg := config.ParseFlags()

	if err := config.EnsureConfigDir(cfg.ConfigDir); err != nil {
		fmt.Fprintf(os.Stderr, "config dir error: %v\n", err)
		os.Exit(1)
	}

	if cfg.UpdateMode {
		handleUpdate(cfg)
		return
	}

	if _, err := os.Stat(cfg.URLsFile); os.IsNotExist(err) {
		fmt.Printf("Domains file not found: %s\n", cfg.URLsFile)
		fmt.Println("Attempting automatic update...\n")

		if err := tryAutoUpdate(cfg); err != nil {
			fmt.Fprintf(os.Stderr, "Auto-update failed: %v\n", err)
			fmt.Fprintf(os.Stderr, "\nPlease run manually: %s --update\n", os.Args[0])
			os.Exit(1)
		}

		fmt.Println()
	}

	runChecker(cfg)
}

func tryAutoUpdate(cfg *config.Config) error {
	fmt.Printf("Trying %d source(s)...\n", len(config.DefaultUpdateSources))

	successURL, err := domain.DownloadFromURLs(config.DefaultUpdateSources, cfg.URLsFile, 30*time.Second)
	if err != nil {
		return fmt.Errorf("all sources failed: %w", err)
	}

	fmt.Printf("✓ Downloaded from: %s\n", successURL)
	return nil
}

func handleUpdate(cfg *config.Config) {
	fmt.Printf("Trying %d source(s) to download domains file...\n", len(config.DefaultUpdateSources))

	successURL, err := domain.DownloadFromURLs(config.DefaultUpdateSources, cfg.URLsFile, 30*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Download failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("\nDomains file updated successfully from:\n  %s\n", successURL)
	fmt.Printf("Saved to: %s\n", cfg.URLsFile)
}

func runChecker(cfg *config.Config) {
	output.PrintBanner()
	startTime := time.Now()

	categories, catOrder, err := domain.LoadFromFile(cfg.URLsFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading %s: %v\n", cfg.URLsFile, err)
		os.Exit(1)
	}

	type job struct {
		url string
		cat string
	}
	var jobs []job
	for _, cat := range catOrder {
		for _, u := range categories[cat] {
			jobs = append(jobs, job{u, cat})
		}
	}
	total := len(jobs)
	if total == 0 {
		fmt.Println("No domains found.")
		return
	}

	fmt.Printf("  %sSites:%s %d  %sCategories:%s %d  %sWorkers:%s %d\n\n",
		output.FgGray(), output.Reset(), total,
		output.FgGray(), output.Reset(), len(catOrder),
		output.FgGray(), output.Reset(), cfg.Workers,
	)
	fmt.Println(output.Cb(output.FgCyan(), "  ── Live Results ─────────────────────────────────────────"))
	fmt.Println()

	siteChecker := checker.NewSiteChecker(
		cfg.HTTPTimeout,
		cfg.TCPTimeout,
		cfg.TLSTimeout,
		cfg.MaxRetries,
		cfg.UserAgent,
	)

	ctx := context.Background()
	jobCh := make(chan job, total)
	resultCh := make(chan checker.CheckResult, total)

	progress := output.NewProgressTracker(total)

	var wg sync.WaitGroup
	for i := 0; i < cfg.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobCh {
				resultCh <- siteChecker.Check(ctx, j.url, j.cat)
				progress.Increment(j.url)
			}
		}()
	}

	progressDone := make(chan struct{})
	go output.RunProgressDisplay(progressDone, progress, 150*time.Millisecond)

	var printWg sync.WaitGroup
	printWg.Add(1)

	catResults := make(map[string][]checker.CheckResult)
	var allResults []checker.CheckResult
	var resultMu sync.Mutex

	go func() {
		defer printWg.Done()
		for r := range resultCh {
			resultMu.Lock()
			catResults[r.Category] = append(catResults[r.Category], r)
			allResults = append(allResults, r)
			done := len(allResults)
			resultMu.Unlock()

			if r.Success() {
				fmt.Print("\r\033[K")
				printLiveResult(r, done, total)
			}
		}
	}()

	for _, j := range jobs {
		jobCh <- j
	}
	close(jobCh)
	wg.Wait()

	close(progressDone)
	close(resultCh)
	printWg.Wait()

	fmt.Print("\r\033[K")

	successCount := 0
	for _, r := range allResults {
		if r.Success() {
			successCount++
		}
	}

	if err := output.SaveJSON(cfg.OutputJSON, allResults); err != nil {
		fmt.Printf("  Warn: JSON write failed: %v\n", err)
	}

	output.PrintStats("✅", "ACCESSIBLE", successCount, total)
	for _, cat := range catOrder {
		output.PrintCategoryBlock(cat, catResults[cat], true)
	}

	output.PrintStats("❌", "BLOCKED / FAILED", total-successCount, total)
	for _, cat := range catOrder {
		output.PrintCategoryBlock(cat, catResults[cat], false)
	}

	output.PrintFinalStats(total, successCount, time.Since(startTime))
}

func printLiveResult(r checker.CheckResult, done, total int) {
	badge := output.StateBadge(r)
	dur := output.DurationBadge(r.DurationMs)
	url := output.TruncateURL(r.URL, 40)

	extra := ""
	if r.Retries > 0 {
		extra += fmt.Sprintf(" \033[90mretry:%d\033[0m", r.Retries)
	}
	if r.TCPLatMs > 0 {
		extra += fmt.Sprintf(" \033[90mtcp:%dms\033[0m", r.TCPLatMs)
	}
	if r.TLSLatMs > 0 {
		extra += fmt.Sprintf(" \033[90mtls:%dms\033[0m", r.TLSLatMs)
	}
	if r.Detail != "" && !r.Success() {
		extra += fmt.Sprintf(" \033[90m(%s)\033[0m", r.Detail)
	}

	fmt.Printf("\r\033[K  \033[90m[%d/%d]\033[0m  %s  \033[37m%-42s\033[0m  %s%s\n",
		done, total,
		badge,
		url,
		dur, extra,
	)
}
