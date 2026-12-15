// Package render formats digests for terminal stdout (styled text, markdown, and JSON).
package render

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/jntm7/firstbyte/notify"
)

// Format identifies the output format for terminal rendering.
type Format string

const (
	// FormatText renders a human-readable terminal digest (styled with Lip Gloss when color is enabled).
	FormatText Format = "text"
	// FormatJSON renders machine-readable JSON to stdout.
	FormatJSON Format = "json"
	// FormatMarkdown renders a Markdown digest to stdout.
	FormatMarkdown Format = "md"
)

// ParseFormat validates and normalizes a format flag value.
func ParseFormat(raw string) (Format, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "text":
		return FormatText, nil
	case "json":
		return FormatJSON, nil
	case "md", "markdown":
		return FormatMarkdown, nil
	default:
		return "", fmt.Errorf("unknown format %q (use text, md, or json)", raw)
	}
}

// Options controls how a digest is rendered to the terminal.
type Options struct {
	Format Format
	Color  bool
	Now    time.Time // optional clock override for relative timestamps in tests
}

// ShouldUseColor reports whether stdout is a terminal and color output is allowed.
func ShouldUseColor(w *os.File, noColorFlag bool) bool {
	if noColorFlag || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	info, err := w.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

// Render writes the digest to w using the requested format.
func Render(w io.Writer, data notify.DigestData, opts Options) error {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}

	switch opts.Format {
	case FormatJSON:
		return renderJSON(w, data)
	case FormatMarkdown:
		return renderMarkdown(w, data, now)
	case "", FormatText:
		return renderText(w, data, opts.Color, now)
	default:
		return fmt.Errorf("unsupported format %q", opts.Format)
	}
}

type jsonDigest struct {
	Date   string      `json:"date"`
	Total  int         `json:"total"`
	Groups []jsonGroup `json:"groups"`
}

type jsonGroup struct {
	Source string        `json:"source"`
	Items  []jsonArticle `json:"items"`
}

type jsonArticle struct {
	Title       string    `json:"title"`
	Link        string    `json:"link"`
	Published   time.Time `json:"published"`
	Description string    `json:"description,omitempty"`
	Source      string    `json:"source"`
}

func renderJSON(w io.Writer, data notify.DigestData) error {
	out := jsonDigest{
		Date:   data.Date,
		Groups: make([]jsonGroup, 0, len(data.Articles)),
	}
	for _, g := range data.Articles {
		items := make([]jsonArticle, 0, len(g.Items))
		for _, a := range g.Items {
			items = append(items, jsonArticle{
				Title:       a.Title,
				Link:        a.Link,
				Published:   a.Published,
				Description: a.Description,
				Source:      a.Source,
			})
		}
		out.Total += len(items)
		out.Groups = append(out.Groups, jsonGroup{Source: g.Source, Items: items})
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("encode json: %w", err)
	}
	return nil
}

func renderMarkdown(w io.Writer, data notify.DigestData, now time.Time) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# FirstByte — %s\n", data.Date)

	if len(data.Articles) == 0 {
		b.WriteString("\nNo new articles.\n")
		_, err := io.WriteString(w, b.String())
		return err
	}

	for _, g := range data.Articles {
		fmt.Fprintf(&b, "\n## %s\n\n", g.Source)
		for _, a := range g.Items {
			age := RelativeTime(a.Published, now)
			fmt.Fprintf(&b, "- [%s](%s) _(%s)_\n", a.Title, a.Link, age)
			if a.Description != "" {
				fmt.Fprintf(&b, "  %s\n", a.Description)
			}
		}
	}

	_, err := io.WriteString(w, b.String())
	return err
}

type textStyles struct {
	header lipgloss.Style
	source lipgloss.Style
	title  lipgloss.Style
	meta   lipgloss.Style
	desc   lipgloss.Style
	link   lipgloss.Style
}

func newTextStyles(color bool) textStyles {
	r := lipgloss.NewRenderer(io.Discard)
	if color {
		r.SetColorProfile(termenv.ANSI256)
	} else {
		r.SetColorProfile(termenv.Ascii)
	}

	return textStyles{
		header: r.NewStyle().Bold(true).Foreground(lipgloss.Color("63")),
		source: r.NewStyle().Bold(true).Foreground(lipgloss.Color("39")),
		title:  r.NewStyle().Bold(true),
		meta:   r.NewStyle().Foreground(lipgloss.Color("244")),
		desc:   r.NewStyle().Foreground(lipgloss.Color("250")),
		link:   r.NewStyle().Foreground(lipgloss.Color("243")).Underline(color),
	}
}

func renderText(w io.Writer, data notify.DigestData, color bool, now time.Time) error {
	styles := newTextStyles(color)

	total := 0
	for _, g := range data.Articles {
		total += len(g.Items)
	}

	var b strings.Builder
	title := fmt.Sprintf("FirstByte — %s", data.Date)
	summary := fmt.Sprintf("(%d articles)", total)
	fmt.Fprintf(&b, "%s %s\n", styles.header.Render(title), styles.meta.Render(summary))

	if total == 0 {
		b.WriteString("\nNo new articles.\n")
		_, err := io.WriteString(w, b.String())
		return err
	}

	for _, g := range data.Articles {
		fmt.Fprintf(&b, "\n%s\n", styles.source.Render(g.Source))
		for i, a := range g.Items {
			age := RelativeTime(a.Published, now)
			fmt.Fprintf(&b, "  %d. %s %s\n", i+1, styles.title.Render(a.Title), styles.meta.Render("("+age+")"))
			if a.Description != "" {
				fmt.Fprintf(&b, "     %s\n", styles.desc.Render(a.Description))
			}
			fmt.Fprintf(&b, "     %s\n", styles.link.Render(a.Link))
		}
	}

	_, err := io.WriteString(w, b.String())
	return err
}

// RelativeTime formats t relative to now (e.g. "2h ago", "15m ago", "3d ago").
func RelativeTime(t, now time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	d := now.Sub(t)
	if d < 0 {
		return "just now"
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}
