package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/jntm7/firstbyte/config"
	"github.com/jntm7/firstbyte/feed"
	"github.com/jntm7/firstbyte/filter"
	"github.com/jntm7/firstbyte/logger"
	"github.com/jntm7/firstbyte/notify"
	"github.com/jntm7/firstbyte/store"
)

type fetchOptions struct {
	sourceFilter   string
	totalLimit     int
	perSourceLimit int
	maxAgeRaw      string
	allowRaw       string
	blockRaw       string
	includeSeen    bool
	headlinesOnly  bool
	keepFullDesc   bool
}

func fetchAndFilter(cfg *config.Config, seen *store.Store, opts fetchOptions, log *logger.Logger) ([]notify.ArticleGroup, []filter.Article, error) {
	if opts.totalLimit < 0 {
		return nil, nil, fmt.Errorf("invalid --limit %d: must be 0 or greater", opts.totalLimit)
	}
	if opts.perSourceLimit < 0 {
		return nil, nil, fmt.Errorf("invalid --per-source %d: must be 0 or greater", opts.perSourceLimit)
	}

	sources, err := selectSources(cfg.EnabledSources(), opts.sourceFilter)
	if err != nil {
		return nil, nil, err
	}

	maxAge := cfg.Filter.MaxAgeDuration
	if opts.maxAgeRaw != "" {
		d, err := time.ParseDuration(opts.maxAgeRaw)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid --max-age %q: %w", opts.maxAgeRaw, err)
		}
		maxAge = d
	}
	allowList := cfg.Filter.AllowList
	if opts.allowRaw != "" {
		allowList = splitCSV(opts.allowRaw)
	}
	blockList := cfg.Filter.BlockList
	if opts.blockRaw != "" {
		blockList = splitCSV(opts.blockRaw)
	}

	log.Info("Fetching feeds...")
	articles, errs := feed.FetchAll(sources)
	for _, e := range errs {
		log.Warn("warning: %v", e)
	}
	log.Info("Fetched %d articles from %d sources", len(articles), len(sources))

	limits := make(map[string]int, len(sources))
	sourceOrder := make([]string, 0, len(sources))
	for _, s := range sources {
		n := s.MaxArticles
		if opts.perSourceLimit > 0 {
			n = opts.perSourceLimit
		}
		limits[s.Name] = n
		sourceOrder = append(sourceOrder, s.Name)
	}

	fresh := filter.FilterByKeywords(articles, allowList, blockList)
	fresh = filter.FilterByMaxAge(fresh, maxAge)
	if seen != nil && !opts.includeSeen {
		fresh = filter.RemoveSeen(fresh, seen)
	}
	fresh = filter.Deduplicate(fresh)
	result := applyLimits(fresh, limits, opts.totalLimit)

	groups := notify.GroupArticles(result, sourceOrder)
	switch {
	case opts.headlinesOnly:
		groups = notify.DropDescriptions(groups)
	case !opts.keepFullDesc:
		groups = notify.TruncateDescriptions(groups, cfg.Email.MaxDescriptionLength)
	}

	return groups, result, nil
}

func selectSources(sources []config.Source, filterCSV string) ([]config.Source, error) {
	wanted := splitCSV(filterCSV)
	if len(wanted) == 0 {
		return sources, nil
	}

	var matched []config.Source
	for _, s := range sources {
		lowerName := strings.ToLower(s.Name)
		for _, w := range wanted {
			if strings.Contains(lowerName, strings.ToLower(w)) {
				matched = append(matched, s)
				break
			}
		}
	}
	if len(matched) == 0 {
		return nil, fmt.Errorf("no enabled sources match %q", filterCSV)
	}
	return matched, nil
}

func applyLimits(articles []filter.Article, perSource map[string]int, totalLimit int) []filter.Article {
	result := filter.TopNPerSourceMap(articles, perSource)
	if totalLimit > 0 {
		result = filter.TopN(result, totalLimit)
	}
	return result
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
