package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"firstbyte/config"
	"firstbyte/logger"
	"firstbyte/notify"
	"firstbyte/render"
	"firstbyte/setup"
	"firstbyte/store"
	"firstbyte/tui"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return runSend(nil)
	}

	switch args[0] {
	case "fetch":
		return runFetch(args[1:])
	case "read":
		return runRead(args[1:])
	case "send":
		return runSend(args[1:])
	case "sources":
		return runSources(args[1:])
	case "init":
		return runInit(args[1:])
	case "test":
		return runTest(args[1:])
	case "help", "-h", "--help":
		return runHelp(args[1:])
	default:
		if strings.HasPrefix(args[0], "-") {
			return runLegacy(args)
		}
		printRootUsage(os.Stderr)
		return fmt.Errorf("unknown command %q (run `firstbyte help` for usage)", args[0])
	}
}

func runFetch(args []string) error {
	fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
	configFlag := fs.String("config", "", "Path to config.yaml")
	sourceFilter := fs.String("source", "", "Comma-separated source names to include")
	limit := fs.Int("limit", 0, "Max total articles across all sources (0 = unlimited)")
	perSource := fs.Int("per-source", 0, "Override max articles per source (0 = use config)")
	maxAge := fs.String("max-age", "", "Override max article age (e.g. 24h, 72h, 0)")
	allow := fs.String("allow", "", "Comma-separated allowlist keywords")
	block := fs.String("block", "", "Comma-separated blocklist keywords")
	formatStr := fs.String("format", "text", "Output format: text, md, or json")
	headlines := fs.Bool("headlines", false, "Show headlines only without descriptions")
	all := fs.Bool("all", false, "Include previously seen articles")
	markSeen := fs.Bool("mark-seen", false, "Mark fetched articles as seen")
	noColor := fs.Bool("no-color", false, "Disable colored terminal output")
	verbose := fs.Bool("verbose", false, "Enable debug-level logging to stderr")
	logFormat := fs.String("log-format", "text", "Log format: text or json")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: firstbyte fetch [flags]\n\nFetch articles and display them in the terminal.")
		fmt.Fprintln(fs.Output(), "\nFlags:")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	format, err := render.ParseFormat(*formatStr)
	if err != nil {
		return err
	}

	log := newLogger(*verbose, *logFormat, true)
	cfg, cfgPath, err := loadAndValidateConfig(*configFlag, false)
	if err != nil {
		return err
	}

	var seen *store.Store
	if !*all || *markSeen {
		s, err := store.New(config.ResolveStorePath(cfg.Store.Path, cfgPath))
		if err != nil {
			return fmt.Errorf("store: %w", err)
		}
		seen = s
	}

	opts := fetchOptions{
		sourceFilter:   *sourceFilter,
		totalLimit:     *limit,
		perSourceLimit: *perSource,
		maxAgeRaw:      *maxAge,
		allowRaw:       *allow,
		blockRaw:       *block,
		includeSeen:    *all,
		headlinesOnly:  *headlines || cfg.Email.HeadlinesOnly,
	}
	groups, result, err := fetchAndFilter(cfg, seen, opts, log)
	if err != nil {
		return err
	}

	data := notify.DigestData{
		Date:     time.Now().Format("Mon, Jan 2, 2006"),
		Articles: groups,
	}
	color := render.ShouldUseColor(os.Stdout, *noColor)
	if err := render.Render(os.Stdout, data, render.Options{Format: format, Color: color}); err != nil {
		return err
	}

	if *markSeen && seen != nil && len(result) > 0 {
		for _, a := range result {
			seen.Mark(a.Link)
		}
		if err := seen.Save(); err != nil {
			return fmt.Errorf("store save: %w", err)
		}
	}
	return nil
}

func runRead(args []string) error {
	fs := flag.NewFlagSet("read", flag.ContinueOnError)
	configFlag := fs.String("config", "", "Path to config.yaml")
	sourceFilter := fs.String("source", "", "Comma-separated source names to include")
	limit := fs.Int("limit", 0, "Max total articles across all sources (0 = unlimited)")
	perSource := fs.Int("per-source", 0, "Override max articles per source (0 = use config)")
	maxAge := fs.String("max-age", "", "Override max article age (e.g. 24h, 72h, 0)")
	allow := fs.String("allow", "", "Comma-separated allowlist keywords")
	block := fs.String("block", "", "Comma-separated blocklist keywords")
	all := fs.Bool("all", false, "Include previously seen articles")
	verbose := fs.Bool("verbose", false, "Enable debug-level logging to stderr")
	logFormat := fs.String("log-format", "text", "Log format: text or json")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: firstbyte read [flags]\n\nFetch articles and browse them in an interactive terminal reader.")
		fmt.Fprintln(fs.Output(), "\nFlags:")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	log := newLogger(*verbose, *logFormat, true)
	cfg, cfgPath, err := loadAndValidateConfig(*configFlag, false)
	if err != nil {
		return err
	}

	seen, err := store.New(config.ResolveStorePath(cfg.Store.Path, cfgPath))
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}

	opts := fetchOptions{
		sourceFilter:   *sourceFilter,
		totalLimit:     *limit,
		perSourceLimit: *perSource,
		maxAgeRaw:      *maxAge,
		allowRaw:       *allow,
		blockRaw:       *block,
		includeSeen:    *all,
		keepFullDesc:   true,
	}
	groups, _, err := fetchAndFilter(cfg, seen, opts, log)
	if err != nil {
		return err
	}
	if len(groups) == 0 {
		fmt.Fprintln(os.Stderr, "No new articles. Run with --all to include previously seen articles.")
		return nil
	}

	markedAny := false
	err = tui.Run(tui.Options{
		Date:   time.Now().Format("Mon, Jan 2, 2006"),
		Groups: groups,
		OnMarkRead: func(link string) {
			seen.Mark(link)
			markedAny = true
		},
	})
	if markedAny {
		if saveErr := seen.Save(); saveErr != nil {
			log.Warn("store save: %v", saveErr)
		}
	}
	return err
}

func runSend(args []string) error {
	fs := flag.NewFlagSet("send", flag.ContinueOnError)
	configFlag := fs.String("config", "", "Path to config.yaml")
	dryRun := fs.Bool("dry-run", false, "Render the HTML email digest to stdout without sending")
	verbose := fs.Bool("verbose", false, "Enable debug-level logging")
	logFormat := fs.String("log-format", "text", "Log format: text or json")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: firstbyte send [flags]\n\nFetch feeds and deliver the HTML email digest.")
		fmt.Fprintln(fs.Output(), "\nFlags:")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	log := newLogger(*verbose, *logFormat, false)
	cfg, cfgPath, err := loadAndValidateConfig(*configFlag, true)
	if err != nil {
		return err
	}

	secrets, err := config.LoadSecrets(config.ResolveEnvPath(cfgPath))
	if err != nil {
		return fmt.Errorf("secrets: %w", err)
	}
	if !*dryRun {
		if err := secrets.Validate(cfg.Notifications); err != nil {
			return fmt.Errorf("secrets: %w", err)
		}
	}

	// open the seen-article store (skip in --dry-run)
	var seen *store.Store
	if !*dryRun {
		s, err := store.New(config.ResolveStorePath(cfg.Store.Path, cfgPath))
		if err != nil {
			return fmt.Errorf("store: %w", err)
		}
		seen = s
		defer func() {
			if err := seen.Save(); err != nil {
				log.Warn("store save: %v", err)
			}
		}()
	}

	opts := fetchOptions{headlinesOnly: cfg.Email.HeadlinesOnly}
	groups, result, err := fetchAndFilter(cfg, seen, opts, log)
	if err != nil {
		return err
	}
	if len(result) == 0 {
		log.Info("No new articles today.")
		return nil
	}

	log.Info("Digest: %d articles across sources", len(result))
	data := notify.DigestData{
		Date:     time.Now().Format("Mon, Jan 2, 2006"),
		Articles: groups,
	}

	if *dryRun {
		html, err := notify.RenderEmail(data, "template")
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(html)
		return err
	}

	delivered := false
	for _, ch := range cfg.Notifications {
		if ch != "email" {
			continue
		}
		log.Info("Sending email...")
		sent, err := notify.SendEmail(cfg.Email, *secrets, data, "template")
		switch {
		case err == nil:
			log.Info("Email sent to %d recipient(s).", sent)
		case sent > 0:
			log.Warn("email: delivered to %d of %d recipients: %v", sent, len(cfg.Email.To), err)
		default:
			log.Error("email: %v", err)
		}
		if sent > 0 {
			delivered = true
		}
	}

	if !delivered {
		return errors.New("digest was not delivered; articles will be retried on the next run")
	}

	for _, a := range result {
		seen.Mark(a.Link)
	}
	return nil
}

func runSources(args []string) error {
	fs := flag.NewFlagSet("sources", flag.ContinueOnError)
	configFlag := fs.String("config", "", "Path to config.yaml")
	formatStr := fs.String("format", "text", "Output format: text or json")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: firstbyte sources [flags]\n\nList configured RSS/Atom/JSON feed sources.")
		fmt.Fprintln(fs.Output(), "\nFlags:")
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

func runInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	configFlag := fs.String("config", "", "Path to write config.yaml")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: firstbyte init [flags]\n\nLaunch the interactive setup wizard to create or edit config.yaml.")
		fmt.Fprintln(fs.Output(), "\nFlags:")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	cfgPath := config.ResolveConfigPath(*configFlag)
	err := setup.Run(cfgPath, embeddedExampleConfig)
	if errors.Is(err, setup.ErrCancelled) {
		fmt.Fprintln(os.Stderr, "Setup cancelled; config unchanged.")
		return nil
	}
	return err
}

func runTest(args []string) error {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	configFlag := fs.String("config", "", "Path to config.yaml")
	verbose := fs.Bool("verbose", false, "Enable debug-level logging")
	logFormat := fs.String("log-format", "text", "Log format: text or json")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: firstbyte test [flags]\n\nSend a test email to verify SMTP configuration and credentials.")
		fmt.Fprintln(fs.Output(), "\nFlags:")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	log := newLogger(*verbose, *logFormat, false)
	cfg, cfgPath, err := loadAndValidateConfig(*configFlag, true)
	if err != nil {
		return err
	}

	secrets, err := config.LoadSecrets(config.ResolveEnvPath(cfgPath))
	if err != nil {
		return fmt.Errorf("secrets: %w", err)
	}
	if err := secrets.Validate(cfg.Notifications); err != nil {
		return fmt.Errorf("secrets: %w", err)
	}

	log.Info("Sending test message...")
	if err := notify.SendTestEmail(cfg.Email, *secrets); err != nil {
		return fmt.Errorf("test: %w", err)
	}
	log.Info("Test message sent.")
	return nil
}

func runLegacy(args []string) error {
	fs := flag.NewFlagSet("firstbyte", flag.ContinueOnError)
	configFlag := fs.String("config", "", "Path to config.yaml")
	dryRun := fs.Bool("dry-run", false, "Render the HTML email digest to stdout without sending")
	testMode := fs.Bool("test", false, "Send a test message to verify credentials")
	initMode := fs.Bool("init", false, "Launch the interactive setup wizard")
	verbose := fs.Bool("verbose", false, "Enable debug-level logging")
	logFormat := fs.String("log-format", "text", "Log format: text or json")
	fs.Usage = func() { printRootUsage(fs.Output()) }
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	var forwarded []string
	if *configFlag != "" {
		forwarded = append(forwarded, "--config", *configFlag)
	}
	if *verbose {
		forwarded = append(forwarded, "--verbose")
	}
	if *logFormat != "text" {
		forwarded = append(forwarded, "--log-format", *logFormat)
	}

	switch {
	case *initMode:
		if *configFlag != "" {
			return runInit([]string{"--config", *configFlag})
		}
		return runInit(nil)
	case *testMode:
		return runTest(forwarded)
	default:
		if *dryRun {
			forwarded = append(forwarded, "--dry-run")
		}
		return runSend(forwarded)
	}
}

func runHelp(args []string) error {
	if len(args) == 0 {
		printRootUsage(os.Stdout)
		return nil
	}
	return run([]string{args[0], "--help"})
}

func printRootUsage(w io.Writer) {
	fmt.Fprintln(w, "FirstByte: fetch your RSS/Atom/JSON feeds in the terminal or email a daily digest.")
	fmt.Fprintln(w, "\nUsage:")
	fmt.Fprintln(w, "  firstbyte <command> [flags]")
	fmt.Fprintln(w, "\nCommands:")
	fmt.Fprintln(w, "  fetch     Fetch articles and display them in the terminal (text, md, json)")
	fmt.Fprintln(w, "  read      Fetch articles and browse them in an interactive TUI reader")
	fmt.Fprintln(w, "  send      Fetch feeds and send the HTML email digest (default when run bare)")
	fmt.Fprintln(w, "  sources   List configured feed sources")
	fmt.Fprintln(w, "  init      Launch the interactive setup wizard")
	fmt.Fprintln(w, "  test      Send a test email to verify SMTP credentials")
	fmt.Fprintln(w, "  help      Show help for a command")
	fmt.Fprintln(w, "\nConfig resolution: --config flag > FIRSTBYTE_CONFIG > ./config.yaml > user config dir.")
	fmt.Fprintln(w, "Run `firstbyte <command> --help` for command-specific flags.")
}

func loadAndValidateConfig(explicitPath string, requireNotifications bool) (*config.Config, string, error) {
	cfgPath := config.ResolveConfigPath(explicitPath)
	cfg, err := config.LoadConfig(cfgPath)
	if err != nil {
		return nil, cfgPath, fmt.Errorf("config (%s): %w", cfgPath, err)
	}
	if requireNotifications {
		if err := cfg.Validate(); err != nil {
			return nil, cfgPath, fmt.Errorf("config: %w", err)
		}
	} else {
		if err := cfg.ValidateSources(); err != nil {
			return nil, cfgPath, fmt.Errorf("config: %w", err)
		}
	}
	return cfg, cfgPath, nil
}

func newLogger(verbose bool, logFormat string, quietDefault bool) *logger.Logger {
	level := logger.LevelInfo
	if quietDefault {
		level = logger.LevelWarn
	}
	if verbose {
		level = logger.LevelDebug
	}
	log := logger.New(level, strings.ToLower(logFormat) == "json")
	logger.Default = log
	return log
}
