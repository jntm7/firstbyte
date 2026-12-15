package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/jntm7/firstbyte/config"
)

func runSources(args []string) error {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "list":
			return runSourcesList(args[1:])
		case "add":
			return runSourcesAdd(args[1:])
		case "remove", "rm":
			return runSourcesRemove(args[1:])
		case "enable":
			return runSourcesSetEnabled(args[1:], true)
		case "disable":
			return runSourcesSetEnabled(args[1:], false)
		case "help":
			printSourcesUsage()
			return nil
		default:
			printSourcesUsage()
			return fmt.Errorf("unknown sources subcommand %q", args[0])
		}
	}
	return runSourcesList(args)
}

func printSourcesUsage() {
	fmt.Fprintln(os.Stdout, "Usage: firstbyte sources [subcommand] [flags]")
	fmt.Fprintln(os.Stdout, "\nSubcommands:")
	fmt.Fprintln(os.Stdout, "  list                       List configured sources (default)")
	fmt.Fprintln(os.Stdout, "  add <name> <url>           Add a new feed source")
	fmt.Fprintln(os.Stdout, "  remove <name>              Remove a feed source (alias: rm)")
	fmt.Fprintln(os.Stdout, "  enable <name>              Enable a disabled source")
	fmt.Fprintln(os.Stdout, "  disable <name>             Disable a source without deleting it")
	fmt.Fprintln(os.Stdout, "\nRun `firstbyte sources <subcommand> --help` for flags.")
}

func runSourcesList(args []string) error {
	fs := flag.NewFlagSet("sources", flag.ContinueOnError)
	configFlag := fs.String("config", "", "Path to config.yaml")
	formatStr := fs.String("format", "text", "Output format: text or json")
	fs.Usage = func() {
		printSourcesUsage()
		fmt.Fprintln(os.Stdout, "\nList flags:")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	cfg, _, err := loadAndValidateConfig(*configFlag, false)
	if err != nil {
		return err
	}

	switch strings.ToLower(strings.TrimSpace(*formatStr)) {
	case "", "text":
		for _, s := range cfg.Sources {
			state := "enabled"
			if !s.IsEnabled() {
				state = "disabled"
			}
			fmt.Printf("%-20s  %-8s  max=%-2d  %s\n", s.Name, state, s.MaxArticles, s.URL)
		}
		return nil
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(cfg.Sources)
	default:
		return fmt.Errorf("unknown format %q (use text or json)", *formatStr)
	}
}

func runSourcesAdd(args []string) error {
	fs := flag.NewFlagSet("sources add", flag.ContinueOnError)
	configFlag := fs.String("config", "", "Path to config.yaml")
	maxArticles := fs.Int("max", 5, "Max articles per digest for this source")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: firstbyte sources add <name> <url> [flags]\n\nAdd a new RSS, Atom, or JSON Feed source to config.yaml.")
		fmt.Fprintln(fs.Output(), "\nFlags:")
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderFlagArgs(args, map[string]bool{"config": true, "max": true})); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 2 {
		return errors.New("usage: firstbyte sources add <name> <url> [--max N]")
	}

	name := strings.TrimSpace(fs.Arg(0))
	rawURL := strings.TrimSpace(fs.Arg(1))
	if err := addSourceToFile(config.ResolveConfigPath(*configFlag), *configFlag != "", name, rawURL, *maxArticles); err != nil {
		return err
	}
	fmt.Printf("Added source %q (%s, max=%d).\n", name, rawURL, *maxArticles)
	return nil
}

func runSourcesRemove(args []string) error {
	fs := flag.NewFlagSet("sources remove", flag.ContinueOnError)
	configFlag := fs.String("config", "", "Path to config.yaml")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: firstbyte sources remove <name> [flags]\n\nRemove a feed source from config.yaml.")
		fmt.Fprintln(fs.Output(), "\nFlags:")
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderFlagArgs(args, map[string]bool{"config": true})); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: firstbyte sources remove <name>")
	}

	name := strings.TrimSpace(fs.Arg(0))
	removed, err := removeSourceFromFile(config.ResolveConfigPath(*configFlag), *configFlag != "", name)
	if err != nil {
		return err
	}
	fmt.Printf("Removed source %q.\n", removed)
	return nil
}

func runSourcesSetEnabled(args []string, enable bool) error {
	verb := "disable"
	if enable {
		verb = "enable"
	}
	fs := flag.NewFlagSet("sources "+verb, flag.ContinueOnError)
	configFlag := fs.String("config", "", "Path to config.yaml")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: firstbyte sources %s <name> [flags]\n\n%s a feed source in config.yaml.\n\nFlags:\n", verb, strings.ToUpper(verb[:1])+verb[1:])
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderFlagArgs(args, map[string]bool{"config": true})); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: firstbyte sources %s <name>", verb)
	}

	name := strings.TrimSpace(fs.Arg(0))
	updated, err := setSourceEnabledInFile(config.ResolveConfigPath(*configFlag), *configFlag != "", name, enable)
	if err != nil {
		return err
	}
	if enable {
		fmt.Printf("Enabled source %q.\n", updated)
	} else {
		fmt.Printf("Disabled source %q.\n", updated)
	}
	return nil
}

func loadRawOrDefault(cfgPath string, explicit bool) (*config.Config, error) {
	cfg, err := config.LoadRaw(cfgPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !explicit && os.Getenv("FIRSTBYTE_CONFIG") == "" {
			return config.ParseRaw(embeddedExampleConfig)
		}
		return nil, fmt.Errorf("config (%s): %w", cfgPath, err)
	}
	return cfg, nil
}

func addSourceToFile(cfgPath string, explicit bool, name, rawURL string, maxArticles int) error {
	if name == "" {
		return errors.New("source name is required")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("invalid feed URL %q (must start with http:// or https://)", rawURL)
	}
	if maxArticles <= 0 {
		return fmt.Errorf("invalid --max %d: must be a positive number", maxArticles)
	}

	cfg, err := loadRawOrDefault(cfgPath, explicit)
	if err != nil {
		return err
	}
	if findSourceIndex(cfg.Sources, name) >= 0 {
		return fmt.Errorf("source %q already exists", name)
	}

	cfg.Sources = append(cfg.Sources, config.Source{
		Name:        name,
		URL:         parsed.String(),
		MaxArticles: maxArticles,
	})
	return config.Save(cfg, cfgPath)
}

func removeSourceFromFile(cfgPath string, explicit bool, name string) (string, error) {
	cfg, err := loadRawOrDefault(cfgPath, explicit)
	if err != nil {
		return "", err
	}
	idx := findSourceIndex(cfg.Sources, name)
	if idx < 0 {
		return "", fmt.Errorf("source %q not found", name)
	}
	if len(cfg.Sources) == 1 {
		return "", errors.New("cannot remove the last remaining source")
	}

	removed := cfg.Sources[idx].Name
	cfg.Sources = append(cfg.Sources[:idx], cfg.Sources[idx+1:]...)
	if len(cfg.EnabledSources()) == 0 {
		return "", fmt.Errorf("cannot remove %q: at least one enabled source must remain", removed)
	}
	return removed, config.Save(cfg, cfgPath)
}

func setSourceEnabledInFile(cfgPath string, explicit bool, name string, enable bool) (string, error) {
	cfg, err := loadRawOrDefault(cfgPath, explicit)
	if err != nil {
		return "", err
	}
	idx := findSourceIndex(cfg.Sources, name)
	if idx < 0 {
		return "", fmt.Errorf("source %q not found", name)
	}

	if enable {
		cfg.Sources[idx].Enabled = nil
	} else {
		disabled := false
		cfg.Sources[idx].Enabled = &disabled
		if len(cfg.EnabledSources()) == 0 {
			return "", fmt.Errorf("cannot disable %q: at least one source must remain enabled", cfg.Sources[idx].Name)
		}
	}
	return cfg.Sources[idx].Name, config.Save(cfg, cfgPath)
}

func findSourceIndex(sources []config.Source, name string) int {
	for i, s := range sources {
		if strings.EqualFold(s.Name, name) {
			return i
		}
	}
	return -1
}

// reorderFlagArgs moves flag arguments ahead of positional arguments so stdlib
// flag.FlagSet accepts flags in either position (e.g. `add Name URL --max 3`).
func reorderFlagArgs(args []string, takesValue map[string]bool) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			flags = append(flags, arg)
			trimmed := strings.TrimLeft(arg, "-")
			if !strings.Contains(trimmed, "=") && takesValue[trimmed] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}
