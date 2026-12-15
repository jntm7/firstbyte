package main

import (
	"os"
	"testing"
	"time"

	"github.com/jntm7/firstbyte/config"
	"github.com/jntm7/firstbyte/filter"
)

func TestLoadAndValidateConfigFallbackToEmbedded(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FIRSTBYTE_CONFIG", "")
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)

	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(orig)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	// terminal commands (requireNotifications=false) fall back to embedded defaults
	cfg, _, err := loadAndValidateConfig("", false)
	if err != nil {
		t.Fatalf("expected embedded fallback, got error: %v", err)
	}
	if len(cfg.EnabledSources()) == 0 {
		t.Fatal("expected default embedded sources, got none")
	}

	// email commands (requireNotifications=true) still require a real config file
	if _, _, err := loadAndValidateConfig("", true); err == nil {
		t.Fatal("expected error for missing config when requireNotifications=true")
	}

	// explicit --config flag still fails if missing
	if _, _, err := loadAndValidateConfig("/nonexistent/config.yaml", false); err == nil {
		t.Fatal("expected error for missing explicit --config path")
	}
}

func TestApplyLimits(t *testing.T) {
	now := time.Now()
	articles := []filter.Article{
		{Title: "A1", Source: "Alpha", Published: now.Add(-1 * time.Hour)},
		{Title: "A2", Source: "Alpha", Published: now.Add(-2 * time.Hour)},
		{Title: "A3", Source: "Alpha", Published: now.Add(-3 * time.Hour)},
		{Title: "B1", Source: "Beta", Published: now.Add(-30 * time.Minute)},
		{Title: "B2", Source: "Beta", Published: now.Add(-4 * time.Hour)},
	}

	tests := []struct {
		name       string
		perSource  map[string]int
		totalLimit int
		wantTitles []string
	}{
		{
			name:       "per-source only",
			perSource:  map[string]int{"Alpha": 1, "Beta": 1},
			totalLimit: 0,
			wantTitles: []string{"B1", "A1"},
		},
		{
			name:       "total limit only",
			perSource:  map[string]int{"Alpha": 5, "Beta": 5},
			totalLimit: 3,
			wantTitles: []string{"B1", "A1", "A2"},
		},
		{
			name:       "per-source and total combined",
			perSource:  map[string]int{"Alpha": 1, "Beta": 2},
			totalLimit: 2,
			wantTitles: []string{"B1", "A1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := applyLimits(articles, tt.perSource, tt.totalLimit)
			if len(got) != len(tt.wantTitles) {
				t.Fatalf("got %d articles, want %d", len(got), len(tt.wantTitles))
			}
			for i, w := range tt.wantTitles {
				if got[i].Title != w {
					t.Errorf("got[%d] = %q, want %q", i, got[i].Title, w)
				}
			}
		})
	}
}

func TestSelectSources(t *testing.T) {
	all := []config.Source{
		{Name: "Hacker News", URL: "https://hn.example/rss"},
		{Name: "Lobsters", URL: "https://lobsters.example/rss"},
		{Name: "Ars Technica", URL: "https://ars.example/rss"},
	}

	tests := []struct {
		name      string
		filterCSV string
		wantNames []string
		wantErr   bool
	}{
		{"empty returns all", "", []string{"Hacker News", "Lobsters", "Ars Technica"}, false},
		{"exact case-insensitive", "lobsters", []string{"Lobsters"}, false},
		{"substring and multiple", "hacker, ars", []string{"Hacker News", "Ars Technica"}, false},
		{"no match returns error", "nonexistent", nil, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectSources(all, tt.filterCSV)
			if (err != nil) != tt.wantErr {
				t.Fatalf("selectSources(%q) err=%v, wantErr=%v", tt.filterCSV, err, tt.wantErr)
			}
			if len(got) != len(tt.wantNames) {
				t.Fatalf("got %d sources, want %d", len(got), len(tt.wantNames))
			}
			for i, w := range tt.wantNames {
				if got[i].Name != w {
					t.Errorf("got[%d] = %q, want %q", i, got[i].Name, w)
				}
			}
		})
	}
}

func TestRunUnknownCommand(t *testing.T) {
	if err := run([]string{"bogus"}); err == nil {
		t.Error("expected error for unknown command, got nil")
	}
}

func TestRunHelp(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"--help"}, {"fetch", "--help"}, {"read", "--help"}, {"sources", "--help"}} {
		if err := run(args); err != nil {
			t.Errorf("run(%v) unexpected error: %v", args, err)
		}
	}
}
