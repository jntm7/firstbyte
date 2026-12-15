package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveConfigPath(t *testing.T) {
	t.Run("explicit flag wins", func(t *testing.T) {
		t.Setenv("FIRSTBYTE_CONFIG", "/env/config.yaml")
		if got := ResolveConfigPath("/flag/config.yaml"); got != "/flag/config.yaml" {
			t.Errorf("got %q, want /flag/config.yaml", got)
		}
	})

	t.Run("env wins when no flag", func(t *testing.T) {
		t.Setenv("FIRSTBYTE_CONFIG", "/env/config.yaml")
		if got := ResolveConfigPath(""); got != "/env/config.yaml" {
			t.Errorf("got %q, want /env/config.yaml", got)
		}
	})

	t.Run("local config.yaml wins over user config dir", func(t *testing.T) {
		t.Setenv("FIRSTBYTE_CONFIG", "")
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("sources: []\n"), 0644); err != nil {
			t.Fatal(err)
		}
		orig, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		defer os.Chdir(orig)
		if err := os.Chdir(dir); err != nil {
			t.Fatal(err)
		}

		if got := ResolveConfigPath(""); got != "config.yaml" {
			t.Errorf("got %q, want config.yaml", got)
		}
	})

	t.Run("falls back to user config dir when no local config", func(t *testing.T) {
		t.Setenv("FIRSTBYTE_CONFIG", "")
		dir := t.TempDir()
		orig, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		defer os.Chdir(orig)
		if err := os.Chdir(dir); err != nil {
			t.Fatal(err)
		}

		got := ResolveConfigPath("")
		if !strings.HasSuffix(got, filepath.Join("firstbyte", "config.yaml")) {
			t.Errorf("expected path ending in firstbyte/config.yaml, got %q", got)
		}
	})
}

func TestResolveStoreAndEnvPaths(t *testing.T) {
	cfgPath := filepath.Join("/home/user/.config/firstbyte", "config.yaml")

	if got := ResolveEnvPath(cfgPath); got != filepath.Join("/home/user/.config/firstbyte", ".env") {
		t.Errorf("ResolveEnvPath = %q", got)
	}
	if got := ResolveStorePath("./seen.json", cfgPath); got != filepath.Join("/home/user/.config/firstbyte", "seen.json") {
		t.Errorf("ResolveStorePath relative = %q", got)
	}
	if got := ResolveStorePath("/var/lib/firstbyte/seen.json", cfgPath); got != "/var/lib/firstbyte/seen.json" {
		t.Errorf("ResolveStorePath absolute = %q", got)
	}
}
