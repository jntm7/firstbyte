package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jntm7/firstbyte/config"
)

func writeTestConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSourcesAddRemoveEnableDisable(t *testing.T) {
	cfgPath := writeTestConfig(t, `sources:
  - name: Hacker News
    url: https://news.ycombinator.com/rss
    max_articles: 3
notifications:
  - email
`)

	// add a new source via CLI with trailing flags
	if err := runSources([]string{"add", "Lobsters", "https://lobste.rs/rss", "--max", "2", "--config", cfgPath}); err != nil {
		t.Fatalf("sources add failed: %v", err)
	}

	// duplicate name (case-insensitive) must fail
	if err := runSources([]string{"add", "lobsters", "https://lobste.rs/rss", "--config", cfgPath}); err == nil {
		t.Fatal("expected duplicate source error, got nil")
	}

	// unsafe URL scheme must fail
	if err := runSources([]string{"add", "Bad", "file:///etc/passwd", "--config", cfgPath}); err == nil {
		t.Fatal("expected invalid URL error, got nil")
	}

	// disable Lobsters (case-insensitive)
	if err := runSources([]string{"disable", "lobsters", "--config", cfgPath}); err != nil {
		t.Fatalf("sources disable failed: %v", err)
	}
	cfg, err := config.LoadRaw(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sources) != 2 || cfg.Sources[1].IsEnabled() {
		t.Fatalf("expected Lobsters disabled, got %+v", cfg.Sources)
	}

	// disabling the last remaining enabled source must fail
	if err := runSources([]string{"disable", "Hacker News", "--config", cfgPath}); err == nil {
		t.Fatal("expected error disabling last enabled source, got nil")
	}

	// re-enable Lobsters
	if err := runSources([]string{"enable", "lobsters", "--config", cfgPath}); err != nil {
		t.Fatalf("sources enable failed: %v", err)
	}
	cfg, err = config.LoadRaw(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Sources[1].IsEnabled() {
		t.Fatalf("expected Lobsters re-enabled, got %+v", cfg.Sources[1])
	}

	// remove Lobsters via rm alias
	if err := runSources([]string{"rm", "lobsters", "--config", cfgPath}); err != nil {
		t.Fatalf("sources rm failed: %v", err)
	}
	cfg, err = config.LoadRaw(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sources) != 1 || cfg.Sources[0].Name != "Hacker News" {
		t.Fatalf("expected only Hacker News remaining, got %+v", cfg.Sources)
	}

	// removing the last source must fail
	if err := runSources([]string{"remove", "Hacker News", "--config", cfgPath}); err == nil {
		t.Fatal("expected error removing last source, got nil")
	}
}
