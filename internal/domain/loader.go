package domain

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type CategoryMap map[string][]string

func LoadFromFile(path string) (CategoryMap, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("open domains file: %w", err)
	}
	defer f.Close()

	return parseDomains(f)
}

func DownloadFromURLs(urls []string, destPath string, timeout time.Duration) (string, error) {
	client := &http.Client{Timeout: timeout}

	var lastErr error
	for _, url := range urls {
		fmt.Printf("  Trying: %s ... ", truncateForDisplay(url, 60))

		if err := downloadSingle(client, url, destPath); err != nil {
			fmt.Printf("FAILED (%v)\n", err)
			lastErr = err
			continue
		}

		fmt.Printf("SUCCESS\n")
		return url, nil
	}

	return "", fmt.Errorf("all %d sources failed, last error: %w", len(urls), lastErr)
}

func downloadSingle(client *http.Client, url, destPath string) error {
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	destDir := filepath.Dir(destPath)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	tmpFile := destPath + ".tmp"
	f, err := os.Create(tmpFile)
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}

	written, err := io.Copy(f, resp.Body)
	f.Close()

	if err != nil {
		os.Remove(tmpFile)
		return fmt.Errorf("write file: %w", err)
	}

	if written == 0 {
		os.Remove(tmpFile)
		return fmt.Errorf("empty response body")
	}

	if err := os.Rename(tmpFile, destPath); err != nil {
		os.Remove(tmpFile)
		return fmt.Errorf("rename file: %w", err)
	}

	return nil
}

func truncateForDisplay(s string, max int) string {
	if len(s) > max {
		return s[:max-3] + "..."
	}
	return s
}

func parseDomains(r io.Reader) (CategoryMap, []string, error) {
	categories := make(CategoryMap)
	var order []string
	currentCategory := "General"

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, ";") {
			continue
		}

		if strings.HasPrefix(line, "#") {
			currentCategory = strings.TrimSpace(line[1:])
			if _, exists := categories[currentCategory]; !exists {
				order = append(order, currentCategory)
			}
			continue
		}

		if !strings.HasPrefix(line, "http") {
			line = "https://" + line
		}
		categories[currentCategory] = append(categories[currentCategory], line)
	}

	return categories, order, scanner.Err()
}
