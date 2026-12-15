package config

import (
	"os"
	"path/filepath"
)

// ResolveConfigPath returns the config file path to use:
// explicit flag > FIRSTBYTE_CONFIG env > ./config.yaml (if present) > user config dir.
func ResolveConfigPath(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if envPath := os.Getenv("FIRSTBYTE_CONFIG"); envPath != "" {
		return envPath
	}
	if _, err := os.Stat("config.yaml"); err == nil {
		return "config.yaml"
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "firstbyte", "config.yaml")
	}
	return "config.yaml"
}

// ResolveEnvPath returns the .env path sitting beside configPath.
func ResolveEnvPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), ".env")
}

// ResolveStorePath resolves a relative store path against configPath's directory
// so a globally installed binary keeps seen.json beside its config.yaml.
func ResolveStorePath(storePath, configPath string) string {
	if filepath.IsAbs(storePath) {
		return storePath
	}
	return filepath.Join(filepath.Dir(configPath), storePath)
}
