package config

import (
	"os"
	"path/filepath"
	"runtime"
	"time"

	flag "github.com/spf13/pflag"
)

var DefaultUpdateSources = []string{
	"https://raw.githubusercontent.com/keyaruga33/netchecker/refs/heads/main/domains.txt",
}

type Config struct {
	URLsFile    string
	OutputJSON  string
	Workers     int
	HTTPTimeout time.Duration
	TCPTimeout  time.Duration
	TLSTimeout  time.Duration
	MaxRetries  int
	UserAgent   string
	UpdateMode  bool
	ConfigDir   string
}

func configDir() string {
	switch runtime.GOOS {
	case "linux", "darwin":
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			return filepath.Join(xdg, "netchecker")
		}
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".config", "netchecker")
	case "windows":
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			return filepath.Join(appdata, "netchecker")
		}
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "AppData", "Roaming", "netchecker")
	default:
		return "."
	}
}

func ParseFlags() *Config {
	cfg := &Config{
		ConfigDir: configDir(),
	}

	defaultURLsPath := filepath.Join(cfg.ConfigDir, "domains.txt")

	flag.StringVarP(&cfg.URLsFile, "urls", "u", defaultURLsPath, "path to domains file")
	flag.StringVarP(&cfg.OutputJSON, "output", "o", filepath.Join(cfg.ConfigDir, "results.json"), "JSON output path")
	flag.IntVarP(&cfg.Workers, "workers", "w", 50, "concurrent workers")
	flag.DurationVarP(&cfg.HTTPTimeout, "http-timeout", "", 20*time.Second, "HTTP client timeout")
	flag.DurationVarP(&cfg.TCPTimeout, "tcp-timeout", "", 6*time.Second, "TCP dial timeout")
	flag.DurationVarP(&cfg.TLSTimeout, "tls-timeout", "", 10*time.Second, "TLS handshake timeout")
	flag.IntVarP(&cfg.MaxRetries, "retries", "r", 2, "max retry attempts")
	flag.StringVarP(&cfg.UserAgent, "user-agent", "a", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36", "HTTP User-Agent")
	flag.BoolVarP(&cfg.UpdateMode, "update", "", false, "update domains file from remote URLs")

	flag.Parse()

	return cfg
}

func EnsureConfigDir(dir string) error {
	return os.MkdirAll(dir, 0755)
}
